package okf_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/okf-memory/okf-agent-memory/pkg/okf"
)

// languageBundle builds an in-memory bundle whose concepts carry only an ID and a title.
func languageBundle(langs []string, titles map[string]string) *okf.Bundle {
	concepts := make(map[string]*okf.Concept, len(titles))
	for id, title := range titles {
		concepts[id] = &okf.Concept{ID: id, Title: title}
	}
	return &okf.Bundle{
		Concepts:        concepts,
		Graph:           map[string][]string{},
		InboundGraph:    map[string][]string{},
		SearchLanguages: langs,
	}
}

func resultIDs(results []okf.SearchResult) []string {
	ids := make([]string, 0, len(results))
	for _, r := range results {
		ids = append(ids, r.ConceptID)
	}
	return ids
}

func TestSearchLanguages_FindsOtherWordForms(t *testing.T) {
	tests := []struct {
		name  string
		langs []string
		query string
		title string
	}{
		{"english plural query", []string{"en"}, "deployments", "Deployment checklist"},
		{"english ies plural", []string{"en"}, "policies", "Retention policy"},
		{"english es plural", []string{"en"}, "databases", "Database migrations"},
		{"german en plural", []string{"de"}, "Freigaben", "Freigabe durch den Product Owner"},
		{"german n plural", []string{"de"}, "Regeln", "Regel für Rabatte"},
		{"german umlaut plural query", []string{"de"}, "Beträge", "Betrag in Cent"},
		{"german sharp s", []string{"de"}, "Strasse", "Straße und Hausnummer"},
		{"german compound word", []string{"de"}, "Betrag", "Rechnungsbeträge werden in Cent gespeichert"},
		{"german compound with four letters", []string{"de"}, "Bank", "Datenbank für Rechnungen"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			titles := map[string]string{
				"target":     tc.title,
				"distractor": "Release notes",
			}

			without := languageBundle(nil, titles).Search(tc.query, 5)
			if slices.Contains(resultIDs(without), "target") {
				t.Fatalf("without profiles Search(%q) already finds %q; the test no longer shows a gap", tc.query, tc.title)
			}

			with := languageBundle(tc.langs, titles).Search(tc.query, 5)
			if got := resultIDs(with); !slices.Equal(got, []string{"target"}) {
				t.Fatalf("with %v Search(%q) = %v, want [target]", tc.langs, tc.query, got)
			}
		})
	}
}

func TestSearchLanguages_RanksExactThenEndingThenCompound(t *testing.T) {
	b := languageBundle([]string{"de"}, map[string]string{
		"exact":    "Betrag",
		"ending":   "Beträge",
		"compound": "Rechnungsbetrag",
	})

	results := b.Search("Betrag", 5)
	if got := resultIDs(results); !slices.Equal(got, []string{"exact", "ending", "compound"}) {
		t.Fatalf("Search(\"Betrag\") order = %v, want [exact ending compound]", got)
	}
	if !(results[0].Score > results[1].Score && results[1].Score > results[2].Score) {
		t.Fatalf("scores must fall strictly by match kind, got %v", results)
	}

	b = languageBundle([]string{"en"}, map[string]string{
		"exact":  "Deployments",
		"ending": "Deployment",
	})
	if got := resultIDs(b.Search("deployments", 5)); !slices.Equal(got, []string{"exact", "ending"}) {
		t.Fatalf("Search(\"deployments\") order = %v, want [exact ending]", got)
	}
}

func TestSearchLanguages_ExactMatchesScoreAsBefore(t *testing.T) {
	titles := map[string]string{
		"auth":    "Authentication flow",
		"billing": "Billing overview",
	}
	off := languageBundle(nil, titles).Search("authentication", 5)
	on := languageBundle([]string{"en", "de"}, titles).Search("authentication", 5)
	if len(off) != 1 || len(on) != 1 {
		t.Fatalf("expected one result each, got off=%v on=%v", off, on)
	}
	if off[0].Score != on[0].Score {
		t.Fatalf("exact match score changed with profiles: off=%v on=%v", off[0].Score, on[0].Score)
	}
}

func TestSearchLanguages_ShortTermsStayExact(t *testing.T) {
	b := languageBundle([]string{"en", "de"}, map[string]string{
		"pipeline": "CI Pipeline Setup",
		"decision": "Architecture Decision Record",
		"logging":  "Audit Log Service",
		"login":    "User Login Flow",
		"catalog":  "Katalog der Produkte",
	})

	if got := resultIDs(b.Search("ci", 5)); !slices.Equal(got, []string{"pipeline"}) {
		t.Fatalf("Search(\"ci\") = %v, want [pipeline]", got)
	}
	if got := resultIDs(b.Search("log", 5)); !slices.Equal(got, []string{"logging"}) {
		t.Fatalf("Search(\"log\") = %v, want [logging]", got)
	}
}

func TestSearchLanguages_CompoundMatchingNeedsCompoundLanguage(t *testing.T) {
	titles := map[string]string{"transport": "Transport layer"}

	if got := resultIDs(languageBundle([]string{"en"}, titles).Search("port", 5)); len(got) != 0 {
		t.Fatalf("English has no compound matching, Search(\"port\") = %v, want none", got)
	}
	if got := resultIDs(languageBundle([]string{"de"}, titles).Search("port", 5)); !slices.Equal(got, []string{"transport"}) {
		t.Fatalf("German compound matching, Search(\"port\") = %v, want [transport]", got)
	}
}

func TestSearchLanguages_CompoundNeedsLeadingWordPart(t *testing.T) {
	// "Brand" (fire) starts with one letter before "rand" (edge); that is no compound word.
	b := languageBundle([]string{"de"}, map[string]string{"fire": "Brand im Rechenzentrum"})
	if got := resultIDs(b.Search("Rand", 5)); len(got) != 0 {
		t.Fatalf("Search(\"Rand\") = %v, want none", got)
	}
}

func TestSearchLanguages_IgnoresFillerWords(t *testing.T) {
	titles := map[string]string{
		"data":     "Die Daten",
		"approval": "Freigabe",
	}

	if got := resultIDs(languageBundle(nil, titles).Search("die Freigabe", 5)); len(got) != 2 {
		t.Fatalf("without profiles the filler word matches too, got %v", got)
	}
	if got := resultIDs(languageBundle([]string{"de"}, titles).Search("die Freigabe", 5)); !slices.Equal(got, []string{"approval"}) {
		t.Fatalf("Search(\"die Freigabe\") = %v, want [approval]", got)
	}
	// A query of filler words only is kept as typed.
	if got := resultIDs(languageBundle([]string{"de"}, titles).Search("die", 5)); !slices.Equal(got, []string{"data"}) {
		t.Fatalf("Search(\"die\") = %v, want [data]", got)
	}
}

func TestSearchLanguages_SeveralProfilesAtOnce(t *testing.T) {
	b := languageBundle([]string{"en", "de"}, map[string]string{
		"deploy":   "Deployment checklist",
		"approval": "Freigabe durch den Product Owner",
	})
	if got := resultIDs(b.Search("deployments", 5)); !slices.Equal(got, []string{"deploy"}) {
		t.Fatalf("Search(\"deployments\") = %v, want [deploy]", got)
	}
	if got := resultIDs(b.Search("Freigaben", 5)); !slices.Equal(got, []string{"approval"}) {
		t.Fatalf("Search(\"Freigaben\") = %v, want [approval]", got)
	}
}

func TestSearchLanguages_UnknownCodeFailsSearch(t *testing.T) {
	b := languageBundle([]string{"xx"}, map[string]string{"a": "Anything"})
	_, err := b.SearchAdvanced(okf.SearchOptions{Query: "anything"})
	if err == nil || !strings.Contains(err.Error(), `invalid search language "xx"`) {
		t.Fatalf("SearchAdvanced() error = %v, want invalid search language", err)
	}
}

func TestRootIndexSearchLanguages(t *testing.T) {
	valid := []struct {
		name string
		yaml string
		want []string
	}{
		{"flow list", "x-okf-memory-search-languages: [en, de]", []string{"en", "de"}},
		{"block list", "x-okf-memory-search-languages:\n  - de\n  - en", []string{"de", "en"}},
		{"case and duplicates", "x-okf-memory-search-languages: [EN, \"de\", en]", []string{"en", "de"}},
		{"single scalar", "x-okf-memory-search-languages: de", []string{"de"}},
	}
	for _, tc := range valid {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			index := "---\nokf_version: \"0.3\"\n" + tc.yaml + "\n---\n# Index\n"
			if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(index), 0o600); err != nil {
				t.Fatal(err)
			}
			b, err := okf.LoadBundle(dir)
			if err != nil {
				t.Fatalf("LoadBundle() failed: %v", err)
			}
			if !slices.Equal(b.SearchLanguages, tc.want) {
				t.Fatalf("SearchLanguages = %v, want %v", b.SearchLanguages, tc.want)
			}
			if _, inExtra := b.Extra[okf.SearchLanguagesKey]; inExtra {
				t.Fatalf("%s must not also appear in Extra: %v", okf.SearchLanguagesKey, b.Extra)
			}
		})
	}

	invalid := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"unknown code", "x-okf-memory-search-languages: [en, fr]", `invalid search language "fr" in index.md (supported: de, en)`},
		{"empty flow list", "x-okf-memory-search-languages: []", "x-okf-memory-search-languages list cannot be empty"},
		{"empty scalar", "x-okf-memory-search-languages:", "x-okf-memory-search-languages list cannot be empty"},
		{"empty item", "x-okf-memory-search-languages: [en, ]", "empty item in x-okf-memory-search-languages list"},
		{"malformed flow list", "x-okf-memory-search-languages: [en, de", "malformed flow list"},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			index := "---\nokf_version: \"0.3\"\n" + tc.yaml + "\n---\n# Index\n"
			if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte(index), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := okf.LoadBundle(dir)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("LoadBundle() error = %v, want %q", err, tc.wantErr)
			}
		})
	}

	t.Run("absent setting keeps profiles off", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "index.md"), []byte("---\nokf_version: \"0.3\"\n---\n# Index\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		b, err := okf.LoadBundle(dir)
		if err != nil {
			t.Fatalf("LoadBundle() failed: %v", err)
		}
		if b.SearchLanguages != nil {
			t.Fatalf("SearchLanguages = %v, want nil", b.SearchLanguages)
		}
	})
}

func TestSearchLayered_VendorBundleUsesItsOwnLanguages(t *testing.T) {
	root := t.TempDir()
	projDir := filepath.Join(root, "project")
	vendorDir := filepath.Join(root, "vendor", "acme")
	emptyDir := filepath.Join(root, "empty")
	for _, d := range []string{projDir, vendorDir, emptyDir} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{
		filepath.Join(projDir, "index.md"):      "---\nokf_version: \"0.3\"\n---\n# Project\n",
		filepath.Join(vendorDir, "index.md"):    "---\nokf_version: \"0.3\"\nx-okf-memory-search-languages: [de]\n---\n# Acme\n",
		filepath.Join(vendorDir, "approval.md"): "---\ntype: Fact\ntitle: Freigabe\ndescription: Wer eine Freigabe erteilt\n---\n# Freigabe\n",
	}
	for p, content := range files {
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	results, err := okf.SearchLayered(okf.LayeredSearchOptions{
		BundleDir:  projDir,
		VendorRoot: filepath.Join(root, "vendor"),
		UserDir:    emptyDir,
		SystemDir:  emptyDir,
		Scope:      "vendor",
		SearchOpts: okf.SearchOptions{Query: "Freigaben", Limit: 5},
	})
	if err != nil {
		t.Fatalf("SearchLayered() failed: %v", err)
	}
	if got := resultIDs(results); !slices.Equal(got, []string{"@acme/approval"}) {
		t.Fatalf("SearchLayered() = %v, want [@acme/approval]", got)
	}
}

func BenchmarkSearchLanguageProfiles(b *testing.B) {
	concepts := make(map[string]*okf.Concept, 100)
	for i := range 100 {
		id := fmt.Sprintf("billing/concept-%03d", i)
		concepts[id] = &okf.Concept{
			ID:          id,
			Title:       fmt.Sprintf("Rechnungsbeträge und Freigaben %d", i),
			Description: "Deployment approvals and invoice amounts stored in cents",
			Body:        "Die Freigabe einer Rechnung erfolgt durch den Product Owner. Every deployment needs a recorded approval.",
		}
	}
	for _, langs := range [][]string{nil, {"en", "de"}} {
		name := "off"
		if langs != nil {
			name = strings.Join(langs, ",")
		}
		bundle := &okf.Bundle{Concepts: concepts, SearchLanguages: langs}
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				bundle.Search("Betrag Freigaben deployments", 5)
			}
		})
	}
}
