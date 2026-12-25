package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCLISearchMinMatch(t *testing.T) {
	bundleDir := t.TempDir()
	files := map[string]string{
		"index.md":   "---\nokf_version: \"0.3\"\n---\n# Root\n",
		"log.md":     "# Log\n",
		"auth.md":    "---\ntype: Decision\ntitle: JWT authentication\ndescription: Token validation for the API gateway\n---\n# JWT\n",
		"billing.md": "---\ntype: Fact\ntitle: Billing overview\ndescription: Invoices and the payment gateway\n---\n# Billing\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(bundleDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	run := func(args ...string) (int, string, string) {
		t.Helper()
		exitCode := 0
		origExit := exitFunc
		exitFunc = func(code int) {
			if exitCode == 0 {
				exitCode = code
			}
		}
		defer func() { exitFunc = origExit }()
		stdout, stderr := captureStdoutStderr(t, func() { cmdSearch(args) })
		return exitCode, stdout, stderr
	}

	searchIDs := func(stdout string) []string {
		t.Helper()
		var results []struct {
			ConceptID string `json:"concept_id"`
		}
		if err := json.Unmarshal([]byte(stdout), &results); err != nil {
			t.Fatalf("invalid JSON output %q: %v", stdout, err)
		}
		var ids []string
		for _, r := range results {
			ids = append(ids, r.ConceptID)
		}
		return ids
	}

	t.Run("without --min-match every hit is kept", func(t *testing.T) {
		code, stdout, stderr := run("jwt gateway", bundleDir, "--scope", "project", "--json")
		if code != 0 {
			t.Fatalf("exit code %d, stderr %q", code, stderr)
		}
		if got := searchIDs(stdout); !slices.Equal(got, []string{"auth", "billing"}) {
			t.Fatalf("results = %v, want [auth billing]", got)
		}
	})

	for _, args := range [][]string{
		{"jwt gateway", bundleDir, "--scope", "project", "--min-match", "1", "--json"},
		{"jwt gateway", bundleDir, "--scope", "project", "--min-match=1", "--json"},
	} {
		t.Run("min match 1 keeps concepts with every word: "+strings.Join(args[2:], " "), func(t *testing.T) {
			code, stdout, stderr := run(args...)
			if code != 0 {
				t.Fatalf("exit code %d, stderr %q", code, stderr)
			}
			if got := searchIDs(stdout); !slices.Equal(got, []string{"auth"}) {
				t.Fatalf("results = %v, want [auth]", got)
			}
		})
	}

	t.Run("empty result names the share", func(t *testing.T) {
		code, stdout, stderr := run("jwt payroll tax", bundleDir, "--scope", "project", "--min-match", "0.5")
		if code != 0 {
			t.Fatalf("exit code %d, stderr %q", code, stderr)
		}
		if !strings.Contains(stdout, "No matching concepts found") || !strings.Contains(stdout, "min match 0.5") {
			t.Fatalf("stdout = %q, want an empty result that names min match 0.5", stdout)
		}
	})

	for _, v := range []string{"1.5", "-0.1", "NaN"} {
		t.Run("rejects "+v, func(t *testing.T) {
			// "=" keeps a negative value from being read as a flag.
			code, _, stderr := run("jwt", bundleDir, "--scope", "project", "--min-match="+v)
			if code != 1 {
				t.Fatalf("exit code %d, want 1", code)
			}
			if !strings.Contains(stderr, "--min-match") {
				t.Fatalf("stderr = %q, want a --min-match error", stderr)
			}
		})
	}
}
