// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const serviceVersion = "0.1.0-dev"

type healthResponse struct {
	Status  string `json:"status"`
	Mode    string `json:"mode"`
	Version string `json:"version"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	cfg, err := parseConfig(os.Args[1:], os.Getenv, os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	context.AfterFunc(ctx, stop)
	if err := run(ctx, cfg, logger); err != nil {
		stop()
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
	stop()
}

func run(ctx context.Context, cfg config, logger *slog.Logger) error {
	if cfg.MigrateSchema {
		return fmt.Errorf("--migrate-schema is not implemented yet")
	}

	ln, err := net.Listen("tcp", ":"+cfg.Port)
	if err != nil {
		return fmt.Errorf("listen on :%s: %w", cfg.Port, err)
	}
	return serve(ctx, ln, cfg, logger)
}

func serve(ctx context.Context, ln net.Listener, cfg config, logger *slog.Logger) error {
	srv := &http.Server{
		Handler:           newMux(cfg.Mode, logger),
		ReadHeaderTimeout: 30 * time.Second,
		// Accommodates long-lived MCP tool and Cloud Tasks handlers.
		ReadTimeout:  5 * time.Minute,
		WriteTimeout: 5 * time.Minute,
		IdleTimeout:  120 * time.Second,
	}

	attrs := []any{
		"mode", cfg.Mode,
		"addr", ln.Addr().String(),
		"project_id", cfg.ProjectID,
		"region", cfg.Region,
		"spanner_instance", cfg.SpannerInstance,
		"spanner_database", cfg.SpannerDatabase,
		"version", serviceVersion,
	}
	if cfg.Mode == modeCore {
		attrs = append(attrs, "approval_mode", cfg.ApprovalMode)
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting migration-core server", attrs...)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("http serve: %w", err)
		}
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutting down migration-core server", "mode", cfg.Mode)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}

func newMux(mode string, logger *slog.Logger) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", healthHandler(mode, logger))
	return mux
}

func healthHandler(mode string, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(healthResponse{
			Status:  "ok",
			Mode:    mode,
			Version: serviceVersion,
		}); err != nil {
			logger.Error("encode health response", "error", err)
		}
	}
}
