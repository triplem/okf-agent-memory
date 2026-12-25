package okf_test

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/okf-memory/okf-agent-memory/pkg/okf"
)

func minMatchBundle() *okf.Bundle {
	return &okf.Bundle{
		Concepts: map[string]*okf.Concept{
			"auth": {
				ID:          "auth",
				Type:        "Decision",
				Title:       "JWT authentication",
				Description: "Token validation for the API gateway",
				CodeRefs:    []string{"pkg/auth/**"},
			},
			"billing": {
				ID:          "billing",
				Type:        "Fact",
				Title:       "Billing overview",
				Description: "Invoices and the payment gateway",
			},
			"pipeline": {
				ID:    "pipeline",
				Type:  "Fact",
				Title: "CI pipeline",
			},
			"decision": {
				ID:    "decision",
				Type:  "Fact",
				Title: "Decision pipeline",
			},
		},
		Graph:        map[string][]string{},
		InboundGraph: map[string][]string{},
	}
}

func minMatchIDs(results []okf.SearchResult) []string {
	ids := make([]string, 0, len(results))
	for _, r := range results {
		ids = append(ids, r.ConceptID)
	}
	return ids
}

func minMatchSearch(t *testing.T, b *okf.Bundle, query string, minMatch float64) []okf.SearchResult {
	t.Helper()
	results, err := b.SearchAdvanced(okf.SearchOptions{Query: query, Limit: 10, MinMatch: minMatch})
	if err != nil {
		t.Fatalf("SearchAdvanced(%q, min %v) failed: %v", query, minMatch, err)
	}
	return results
}

func TestSearchMinMatch_DefaultKeepsEveryHit(t *testing.T) {
	b := minMatchBundle()
	if got := minMatchIDs(minMatchSearch(t, b, "jwt gateway", 0)); !slices.Equal(got, minMatchIDs(b.Search("jwt gateway", 10))) || len(got) != 2 {
		t.Fatalf("MinMatch 0 = %v, want the two OR-combined hits of Search", got)
	}
}

func TestSearchMinMatch_KeepsConceptsWithEnoughQueryWords(t *testing.T) {
	b := minMatchBundle()
	tests := []struct {
		query    string
		minMatch float64
		want     []string
	}{
		{"jwt gateway", 1, []string{"auth"}},              // billing has only "gateway"
		{"jwt gateway", 0.5, []string{"auth", "billing"}}, // one of two words is enough
		{"jwt payroll", 0.5, []string{"auth"}},            // exactly half
		{"jwt payroll tax", 0.5, nil},                     // one of three is not enough
		{"authentic gateway", 1, []string{"auth"}},        // a word beginning counts as a match
	}
	for _, tc := range tests {
		got := minMatchIDs(minMatchSearch(t, b, tc.query, tc.minMatch))
		if !slices.Equal(got, tc.want) && !(len(got) == 0 && len(tc.want) == 0) {
			t.Errorf("Search(%q, min %v) = %v, want %v", tc.query, tc.minMatch, got, tc.want)
		}
	}
}

func TestSearchMinMatch_CountsDistinctQueryWords(t *testing.T) {
	// "jwt jwt payroll" has two distinct words; auth contains one of them (0.5).
	// Counting the repeated word twice would give 2/3 and wrongly pass 0.6.
	if got := minMatchIDs(minMatchSearch(t, minMatchBundle(), "jwt jwt payroll", 0.6)); len(got) != 0 {
		t.Fatalf("Search(\"jwt jwt payroll\", min 0.6) = %v, want none", got)
	}
}

func TestSearchMinMatch_UsesTheSameMatchingRule(t *testing.T) {
	// "ci" is shorter than four runes and needs an exact match, so "decision" does not contain it.
	if got := minMatchIDs(minMatchSearch(t, minMatchBundle(), "ci pipeline", 1)); !slices.Equal(got, []string{"pipeline"}) {
		t.Fatalf("Search(\"ci pipeline\", min 1) = %v, want [pipeline]", got)
	}
}

func TestSearchMinMatch_DoesNotChangeScoresOrOrder(t *testing.T) {
	b := minMatchBundle()
	// billing and pipeline contain two of the four words; auth and decision only one.
	all := minMatchSearch(t, b, "gateway invoices pipeline ci", 0)
	filtered := minMatchSearch(t, b, "gateway invoices pipeline ci", 0.5)

	var want []okf.SearchResult
	for _, r := range all {
		if r.ConceptID != "auth" && r.ConceptID != "decision" {
			want = append(want, r)
		}
	}
	if len(all) != 4 || len(want) != 2 {
		t.Fatalf("setup: all = %v", minMatchIDs(all))
	}
	if len(filtered) != len(want) {
		t.Fatalf("filtered = %v, want %v", minMatchIDs(filtered), minMatchIDs(want))
	}
	for i := range want {
		if filtered[i].ConceptID != want[i].ConceptID || filtered[i].Score != want[i].Score {
			t.Fatalf("result %d = %s (%v), want %s (%v)", i, filtered[i].ConceptID, filtered[i].Score, want[i].ConceptID, want[i].Score)
		}
	}
}

func TestSearchMinMatch_AppliesToTextQueriesOnly(t *testing.T) {
	b := minMatchBundle()

	// Concepts governing a path are never hidden, even when the query does not match them.
	results, err := b.SearchAdvanced(okf.SearchOptions{TargetPath: "pkg/auth/jwt.go", Query: "unrelated words", MinMatch: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := minMatchIDs(results); !slices.Equal(got, []string{"auth"}) {
		t.Fatalf("for-path search = %v, want [auth]", got)
	}

	// A filter without a query has no query words to count.
	results, err = b.SearchAdvanced(okf.SearchOptions{Filter: "type=Decision", MinMatch: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := minMatchIDs(results); !slices.Equal(got, []string{"auth"}) {
		t.Fatalf("filter search = %v, want [auth]", got)
	}

	// A query combined with a filter is a text query, so the share applies.
	results, err = b.SearchAdvanced(okf.SearchOptions{Query: "pipeline payroll", Filter: "type=Fact", MinMatch: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := minMatchIDs(results); len(got) != 0 {
		t.Fatalf("query with filter = %v, want none", got)
	}
}

func TestSearchMinMatch_RejectsValuesOutsideZeroToOne(t *testing.T) {
	b := minMatchBundle()
	for _, v := range []float64{-0.1, 1.5, math.NaN(), math.Inf(1)} {
		_, err := b.SearchAdvanced(okf.SearchOptions{Query: "jwt", MinMatch: v})
		if err == nil || !strings.Contains(err.Error(), "min_match") {
			t.Errorf("SearchAdvanced(MinMatch %v) error = %v, want min_match error", v, err)
		}
	}
}

func TestSearchLayered_RejectsInvalidMinMatch(t *testing.T) {
	root := t.TempDir()
	projDir := filepath.Join(root, "project")
	if err := os.MkdirAll(projDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "index.md"), []byte("---\nokf_version: \"0.3\"\n---\n# Project\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The user layer drops its own search errors, so the value must be checked before any layer runs.
	_, err := okf.SearchLayered(okf.LayeredSearchOptions{
		BundleDir:  projDir,
		VendorRoot: filepath.Join(root, "vendor"),
		UserDir:    filepath.Join(root, "user"),
		SystemDir:  filepath.Join(root, "system"),
		Scope:      "user",
		SearchOpts: okf.SearchOptions{Query: "jwt", MinMatch: 2},
	})
	if err == nil || !strings.Contains(err.Error(), "min_match") {
		t.Fatalf("SearchLayered() error = %v, want min_match error", err)
	}
}
