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
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestHealthEndpoint(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	for _, mode := range []string{modeCore, modeApprover} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()

			mux := newMux(mode, logger)

			req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET /api/v1/health status = %d, want %d", rec.Code, http.StatusOK)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want %q", ct, "application/json")
			}

			var got healthResponse
			if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
				t.Fatalf("decode health response: %v", err)
			}
			want := healthResponse{
				Status:  "ok",
				Mode:    mode,
				Version: serviceVersion,
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("health response mismatch (-want +got):\n%s", diff)
			}

			postReq := httptest.NewRequest(http.MethodPost, "/api/v1/health", nil)
			postRec := httptest.NewRecorder()
			mux.ServeHTTP(postRec, postReq)
			if postRec.Code != http.StatusMethodNotAllowed {
				t.Errorf("POST /api/v1/health status = %d, want %d", postRec.Code, http.StatusMethodNotAllowed)
			}
		})
	}
}

func TestRunMigrateSchema(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	err := run(context.Background(), config{MigrateSchema: true}, logger)
	if err == nil || !strings.Contains(err.Error(), "not implemented yet") {
		t.Fatalf("run(--migrate-schema) err = %v, want substring %q", err, "not implemented yet")
	}
}

func TestServeGracefulShutdown(t *testing.T) {
	t.Parallel()

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfg := config{
		Mode:            modeCore,
		ProjectID:       "my-proj",
		Region:          "us-central1",
		SpannerInstance: "my-inst",
		SpannerDatabase: "my-meta-db",
		ApprovalMode:    approvalModeOOB,
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- serve(ctx, ln, cfg, logger)
	}()

	resp, err := http.Get("http://" + ln.Addr().String() + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET /api/v1/health: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("serve() returned error on shutdown: %v", err)
	}
}
