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
	"errors"
	"flag"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func baseCoreEnv() map[string]string {
	return map[string]string{
		"CORE_PROJECT_ID":        "my-proj",
		"CORE_SPANNER_INSTANCE":  "my-inst",
		"CORE_SPANNER_DATABASE":  "my-meta-db",
		"CORE_APPROVER_BASE_URL": "https://approver.example.com",
	}
}

func mapGetenv(m map[string]string) func(string) string {
	return func(k string) string {
		return m[k]
	}
}

func TestParseConfig(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		args            []string
		env             func() map[string]string
		want            config
		wantErrContains string
	}{
		{
			name: "default core oob mode trims trailing slash",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVER_BASE_URL"] = "https://approver.example.com/"
				return e
			},
			want: config{
				Mode:            modeCore,
				Port:            "8080",
				ProjectID:       "my-proj",
				Region:          "us-central1",
				SpannerInstance: "my-inst",
				SpannerDatabase: "my-meta-db",
				ApprovalMode:    approvalModeOOB,
				ApproverBaseURL: "https://approver.example.com",
				ApprovalTTL:     15 * time.Minute,
			},
		},
		{
			name: "CORE_PROJECT_ID takes precedence over GOOGLE_CLOUD_PROJECT",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["GOOGLE_CLOUD_PROJECT"] = "other-proj"
				return e
			},
			want: config{
				Mode:            modeCore,
				Port:            "8080",
				ProjectID:       "my-proj",
				Region:          "us-central1",
				SpannerInstance: "my-inst",
				SpannerDatabase: "my-meta-db",
				ApprovalMode:    approvalModeOOB,
				ApproverBaseURL: "https://approver.example.com",
				ApprovalTTL:     15 * time.Minute,
			},
		},
		{
			name: "boolean fallback mode without approver url",
			env: func() map[string]string {
				e := baseCoreEnv()
				delete(e, "CORE_APPROVER_BASE_URL")
				e["CORE_APPROVAL_MODE"] = "boolean"
				e["CORE_APPROVAL_TTL"] = "30m"
				e["CORE_REQUIRE_TWO_PERSON_APPROVAL"] = "true"
				e["PORT"] = "9090"
				return e
			},
			want: config{
				Mode:                     modeCore,
				Port:                     "9090",
				ProjectID:                "my-proj",
				Region:                   "us-central1",
				SpannerInstance:          "my-inst",
				SpannerDatabase:          "my-meta-db",
				ApprovalMode:             approvalModeBoolean,
				ApprovalTTL:              30 * time.Minute,
				RequireTwoPersonApproval: true,
			},
		},
		{
			name: "approver mode via CORE_SERVER_MODE env leaves core fields zero",
			env: func() map[string]string {
				return map[string]string{
					"CORE_SERVER_MODE":           "approver",
					"GOOGLE_CLOUD_PROJECT":       "fallback-proj",
					"CORE_SPANNER_INSTANCE":      "my-inst",
					"CORE_SPANNER_METADATA_DB":   "meta-db",
					"CORE_SPANNER_DATABASE_ROLE": "approver_role",
					"CORE_IAP_AUDIENCE":          "/projects/123/global/backendServices/456",
				}
			},
			want: config{
				Mode:                modeApprover,
				Port:                "8080",
				ProjectID:           "fallback-proj",
				Region:              "us-central1",
				SpannerInstance:     "my-inst",
				SpannerDatabase:     "meta-db",
				SpannerDatabaseRole: "approver_role",
				IAPAudience:         "/projects/123/global/backendServices/456",
			},
		},
		{
			name: "migrate-schema mode skips server-only fields",
			args: []string{"--migrate-schema"},
			env: func() map[string]string {
				return map[string]string{
					"CORE_PROJECT_ID":       "my-proj",
					"CORE_SPANNER_INSTANCE": "my-inst",
					"CORE_SPANNER_DATABASE": "my-meta-db",
				}
			},
			want: config{
				Mode:            modeCore,
				MigrateSchema:   true,
				ProjectID:       "my-proj",
				Region:          "us-central1",
				SpannerInstance: "my-inst",
				SpannerDatabase: "my-meta-db",
			},
		},
		{
			name: "flag overrides CORE_SERVER_MODE",
			args: []string{"--mode=core"},
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_SERVER_MODE"] = "approver"
				return e
			},
			want: config{
				Mode:            modeCore,
				Port:            "8080",
				ProjectID:       "my-proj",
				Region:          "us-central1",
				SpannerInstance: "my-inst",
				SpannerDatabase: "my-meta-db",
				ApprovalMode:    approvalModeOOB,
				ApproverBaseURL: "https://approver.example.com",
				ApprovalTTL:     15 * time.Minute,
			},
		},
		{
			name: "approval ttl minimum boundary 1m",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVAL_TTL"] = "1m"
				return e
			},
			want: config{
				Mode:            modeCore,
				Port:            "8080",
				ProjectID:       "my-proj",
				Region:          "us-central1",
				SpannerInstance: "my-inst",
				SpannerDatabase: "my-meta-db",
				ApprovalMode:    approvalModeOOB,
				ApproverBaseURL: "https://approver.example.com",
				ApprovalTTL:     time.Minute,
			},
		},
		{
			name: "approval ttl maximum boundary 24h",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVAL_TTL"] = "24h"
				return e
			},
			want: config{
				Mode:            modeCore,
				Port:            "8080",
				ProjectID:       "my-proj",
				Region:          "us-central1",
				SpannerInstance: "my-inst",
				SpannerDatabase: "my-meta-db",
				ApprovalMode:    approvalModeOOB,
				ApproverBaseURL: "https://approver.example.com",
				ApprovalTTL:     24 * time.Hour,
			},
		},
		{
			name: "oob mode requires approver base url",
			env: func() map[string]string {
				e := baseCoreEnv()
				delete(e, "CORE_APPROVER_BASE_URL")
				return e
			},
			wantErrContains: "CORE_APPROVER_BASE_URL is required",
		},
		{
			name: "oob mode rejects non-http approver base url",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVER_BASE_URL"] = "ftp://bad.example.com"
				return e
			},
			wantErrContains: "valid http(s) URL",
		},
		{
			name: "oob mode rejects hostless approver base url",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVER_BASE_URL"] = "https://"
				return e
			},
			wantErrContains: "valid http(s) URL",
		},
		{
			name: "invalid approval mode",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVAL_MODE"] = "magic"
				return e
			},
			wantErrContains: "CORE_APPROVAL_MODE",
		},
		{
			name: "approver mode missing iap audience",
			args: []string{"--mode=approver"},
			env: func() map[string]string {
				return map[string]string{
					"CORE_PROJECT_ID":       "my-proj",
					"CORE_SPANNER_INSTANCE": "my-inst",
					"CORE_SPANNER_DATABASE": "my-meta-db",
				}
			},
			wantErrContains: "CORE_IAP_AUDIENCE",
		},
		{
			name: "approval ttl below 1m",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVAL_TTL"] = "30s"
				return e
			},
			wantErrContains: "CORE_APPROVAL_TTL",
		},
		{
			name: "approval ttl above 24h",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVAL_TTL"] = "25h"
				return e
			},
			wantErrContains: "CORE_APPROVAL_TTL",
		},
		{
			name: "approval ttl unparseable",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_APPROVAL_TTL"] = "not-a-duration"
				return e
			},
			wantErrContains: "CORE_APPROVAL_TTL",
		},
		{
			name:            "invalid mode flag",
			args:            []string{"--mode=invalid"},
			env:             baseCoreEnv,
			wantErrContains: "--mode / CORE_SERVER_MODE",
		},
		{
			name: "invalid CORE_SERVER_MODE env",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_SERVER_MODE"] = "invalid"
				return e
			},
			wantErrContains: "--mode / CORE_SERVER_MODE",
		},
		{
			name:            "unknown flag",
			args:            []string{"--unknown"},
			env:             baseCoreEnv,
			wantErrContains: "parse flags",
		},
		{
			name:            "unexpected positional args",
			args:            []string{"extra"},
			env:             baseCoreEnv,
			wantErrContains: "unexpected positional arguments",
		},
		{
			name: "missing project id",
			env: func() map[string]string {
				e := baseCoreEnv()
				delete(e, "CORE_PROJECT_ID")
				return e
			},
			wantErrContains: "missing required configuration",
		},
		{
			name: "missing spanner instance",
			env: func() map[string]string {
				e := baseCoreEnv()
				delete(e, "CORE_SPANNER_INSTANCE")
				return e
			},
			wantErrContains: "missing required configuration",
		},
		{
			name: "missing spanner database",
			env: func() map[string]string {
				e := baseCoreEnv()
				delete(e, "CORE_SPANNER_DATABASE")
				return e
			},
			wantErrContains: "missing required configuration",
		},
		{
			name: "invalid two person bool",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["CORE_REQUIRE_TWO_PERSON_APPROVAL"] = "maybe"
				return e
			},
			wantErrContains: "CORE_REQUIRE_TWO_PERSON_APPROVAL",
		},
		{
			name: "port above range",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["PORT"] = "70000"
				return e
			},
			wantErrContains: "PORT",
		},
		{
			name: "port zero",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["PORT"] = "0"
				return e
			},
			wantErrContains: "PORT",
		},
		{
			name: "port non-numeric",
			env: func() map[string]string {
				e := baseCoreEnv()
				e["PORT"] = "abc"
				return e
			},
			wantErrContains: "PORT",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := parseConfig(tc.args, mapGetenv(tc.env()), nil)
			if tc.wantErrContains != "" {
				if err == nil {
					t.Fatalf("parseConfig() expected error containing %q, got nil (%+v)", tc.wantErrContains, got)
				}
				if !strings.Contains(err.Error(), tc.wantErrContains) {
					t.Fatalf("parseConfig() error = %q, want substring %q", err.Error(), tc.wantErrContains)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseConfig() unexpected error: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("parseConfig() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestParseConfigHelp(t *testing.T) {
	t.Parallel()

	_, err := parseConfig([]string{"--help"}, mapGetenv(baseCoreEnv()), nil)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("parseConfig(--help) err = %v, want flag.ErrHelp", err)
	}
}
