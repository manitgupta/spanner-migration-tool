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

// Package main implements the migration-core dual-mode server and schema migrator CLI.
package main

import (
	"flag"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	modeCore     = "core"
	modeApprover = "approver"

	approvalModeOOB     = "oob"
	approvalModeBoolean = "boolean"

	defaultPort        = "8080"
	defaultRegion      = "us-central1"
	defaultApprovalTTL = 15 * time.Minute
	minApprovalTTL     = time.Minute
	maxApprovalTTL     = 24 * time.Hour
)

type config struct {
	Mode                     string
	MigrateSchema            bool
	Port                     string
	ProjectID                string
	Region                   string
	SpannerInstance          string
	SpannerDatabase          string
	SpannerDatabaseRole      string
	ApprovalMode             string
	ApproverBaseURL          string
	ApprovalTTL              time.Duration
	RequireTwoPersonApproval bool
	IAPAudience              string
}

func parseConfig(args []string, getenv func(string) string, usageOut io.Writer) (config, error) {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if usageOut == nil {
		usageOut = io.Discard
	}

	fs := flag.NewFlagSet("migration-core", flag.ContinueOnError)
	fs.SetOutput(usageOut)

	defaultMode := firstNonEmpty(getenv("CORE_SERVER_MODE"), modeCore)
	modeFlag := fs.String("mode", defaultMode, "server mode: core or approver")
	migrateSchema := fs.Bool("migrate-schema", false, "apply idempotent Spanner metadata schema DDL and exit")
	if err := fs.Parse(args); err != nil {
		return config{}, fmt.Errorf("parse flags: %w", err)
	}
	if fs.NArg() > 0 {
		return config{}, fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	cfg := config{
		Mode:                strings.ToLower(strings.TrimSpace(*modeFlag)),
		MigrateSchema:       *migrateSchema,
		Port:                firstNonEmpty(getenv("PORT"), defaultPort),
		ProjectID:           firstNonEmpty(getenv("CORE_PROJECT_ID"), getenv("GOOGLE_CLOUD_PROJECT")),
		Region:              firstNonEmpty(getenv("CORE_REGION"), defaultRegion),
		SpannerInstance:     strings.TrimSpace(getenv("CORE_SPANNER_INSTANCE")),
		SpannerDatabase:     firstNonEmpty(getenv("CORE_SPANNER_DATABASE"), getenv("CORE_SPANNER_METADATA_DB")),
		SpannerDatabaseRole: strings.TrimSpace(getenv("CORE_SPANNER_DATABASE_ROLE")),
		ApprovalMode:        strings.ToLower(firstNonEmpty(getenv("CORE_APPROVAL_MODE"), approvalModeOOB)),
		ApproverBaseURL:     strings.TrimRight(strings.TrimSpace(getenv("CORE_APPROVER_BASE_URL")), "/"),
		ApprovalTTL:         defaultApprovalTTL,
		IAPAudience:         strings.TrimSpace(getenv("CORE_IAP_AUDIENCE")),
	}

	if cfg.Mode != modeCore && cfg.Mode != modeApprover {
		return config{}, fmt.Errorf("invalid --mode %q (want %q or %q)", *modeFlag, modeCore, modeApprover)
	}

	if cfg.ProjectID == "" || cfg.SpannerInstance == "" || cfg.SpannerDatabase == "" {
		return config{}, fmt.Errorf(
			"missing required configuration: CORE_PROJECT_ID=%q CORE_SPANNER_INSTANCE=%q CORE_SPANNER_DATABASE=%q",
			cfg.ProjectID, cfg.SpannerInstance, cfg.SpannerDatabase,
		)
	}

	if cfg.MigrateSchema {
		return cfg, nil
	}

	portNum, err := strconv.Atoi(cfg.Port)
	if err != nil || portNum < 1 || portNum > 65535 {
		return config{}, fmt.Errorf("PORT must be an integer between 1 and 65535 (got %q)", cfg.Port)
	}

	requireTwoPerson, err := parseBoolEnv(getenv("CORE_REQUIRE_TWO_PERSON_APPROVAL"), "CORE_REQUIRE_TWO_PERSON_APPROVAL")
	if err != nil {
		return config{}, err
	}
	cfg.RequireTwoPersonApproval = requireTwoPerson

	if cfg.Mode == modeApprover {
		if cfg.IAPAudience == "" {
			return config{}, fmt.Errorf("approver mode requires CORE_IAP_AUDIENCE")
		}
		return cfg, nil
	}

	switch cfg.ApprovalMode {
	case approvalModeOOB:
		if err := validateHTTPURL("CORE_APPROVER_BASE_URL", cfg.ApproverBaseURL); err != nil {
			return config{}, err
		}
	case approvalModeBoolean:
	default:
		return config{}, fmt.Errorf("CORE_APPROVAL_MODE must be %q or %q (got %q)", approvalModeOOB, approvalModeBoolean, cfg.ApprovalMode)
	}

	if rawTTL := strings.TrimSpace(getenv("CORE_APPROVAL_TTL")); rawTTL != "" {
		ttl, err := time.ParseDuration(rawTTL)
		if err != nil || ttl < minApprovalTTL || ttl > maxApprovalTTL {
			return config{}, fmt.Errorf("CORE_APPROVAL_TTL must be a duration between %s and %s (got %q)", minApprovalTTL, maxApprovalTTL, rawTTL)
		}
		cfg.ApprovalTTL = ttl
	}

	return cfg, nil
}

func validateHTTPURL(name, raw string) error {
	if raw == "" {
		return fmt.Errorf("%s is required when CORE_APPROVAL_MODE=%s", name, approvalModeOOB)
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s must be a valid http(s) URL (got %q)", name, raw)
	}
	return nil
}

func parseBoolEnv(raw, name string) (bool, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return false, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false (got %q)", name, v)
	}
	return b, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
