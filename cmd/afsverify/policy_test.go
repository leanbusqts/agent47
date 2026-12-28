package main

import (
	"strings"
	"testing"
)

const cleanReportJSON = `{"agent_readiness":{"status":"ready","dimensions":{"safety":"ready"}},"deep_audit":{"drift_findings":[],"prompt_findings":[],"truncations":[]}}`

func TestCheckCleanReport(t *testing.T) {
	cases := []struct {
		name, old, new, want string
		wantReady            bool
	}{
		{name: "clean", wantReady: true},
		{name: "incomplete readiness is allowed", old: `"status":"ready"`, new: `"status":"not_ready"`},
		{name: "incomplete readiness", old: `"status":"ready"`, new: `"status":"partial"`, wantReady: true, want: "readiness is"},
		{name: "unsafe", old: `"safety":"ready"`, new: `"safety":"partial"`, want: "safety is"},
		{name: "truncated", old: `"truncations":[]`, new: `"truncations":[{"reason":"limit"}]`, want: "unexpected truncations"},
		{name: "stale reference", old: `"drift_findings":[]`, new: `"drift_findings":[{"rule_id":"PA-008"}]`, want: "unexpected stale reference"},
		{name: "prompt finding", old: `"prompt_findings":[]`, new: `"prompt_findings":[{"rule_id":"PA-001"}]`, wantReady: true, want: "unexpected findings"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := cleanReportJSON
			if tc.old != "" {
				raw = strings.Replace(raw, tc.old, tc.new, 1)
			}
			report, err := parseDeepReport([]byte(raw))
			if err != nil {
				t.Fatal(err)
			}
			err = checkCleanReport(report, tc.wantReady)
			if tc.want == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("got error %v, want %q", err, tc.want)
			}
		})
	}
}

func TestParseDeepReportRejectsIncompleteOutput(t *testing.T) {
	for _, raw := range []string{"[INFO] text", `{}`, `{"agent_readiness":{}}`, `{"deep_audit":{}}`} {
		if _, err := parseDeepReport([]byte(raw)); err == nil {
			t.Errorf("expected %q to be rejected", raw)
		}
	}
}

func TestHasStaleReferenceMatchesPolicyPath(t *testing.T) {
	raw := strings.Replace(cleanReportJSON, `"drift_findings":[]`, `"drift_findings":[{"rule_id":"PA-008","path":"AGENTS.md","evidence":"referenced path is absent: docs/a.md"}]`, 1)
	report, err := parseDeepReport([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !hasStaleReference(report, "docs/a.md") || hasStaleReference(report, "docs/b.md") {
		t.Fatal("stale references must match the exact missing path")
	}
}
