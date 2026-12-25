package okf

import (
	"slices"
	"testing"
	"unicode/utf8"
)

func TestLanguageProfileEndings(t *testing.T) {
	tests := []struct {
		lang string
		word string // lowercase and already folded
		want string
	}{
		{"en", "deployments", "deployment"},
		{"en", "policies", "policy"},
		{"en", "applied", "apply"},
		{"en", "deploying", "deploy"},
		{"en", "approved", "approv"},
		{"en", "classes", "class"},
		{"en", "types", "type"},        // "es" would leave three letters, so "s" applies
		{"en", "status", "status"},     // no "s" after u
		{"en", "analysis", "analysis"}, // no "s" after i
		{"en", "class", "class"},       // no "s" after s
		{"en", "uses", "uses"},         // every stem would be shorter than four letters
		{"en", "string", "string"},     // "str" is too short
		{"en", "need", "need"},
		{"de", "freigaben", "freigab"},
		{"de", "freigabe", "freigab"},
		{"de", "betrage", "betrag"},
		{"de", "regeln", "regel"},
		{"de", "kunden", "kund"},
		{"de", "kindern", "kind"},
		{"de", "autos", "auto"},
		{"de", "prozess", "prozess"},   // no "s" after s
		{"de", "name", "name"},         // "nam" is too short
		{"de", "rechnung", "rechnung"}, // derivational endings such as -ung stay
	}
	for _, tc := range tests {
		p, ok := languageProfiles[tc.lang]
		if !ok {
			t.Fatalf("no profile %q", tc.lang)
		}
		if got := p.stripEnding(tc.word); got != tc.want {
			t.Errorf("%s stripEnding(%q) = %q, want %q", tc.lang, tc.word, got, tc.want)
		}
	}
}

func TestLanguageProfileFolding(t *testing.T) {
	p, err := newSearchProfile([]string{"de"})
	if err != nil {
		t.Fatal(err)
	}
	for in, want := range map[string]string{
		"straße":  "strasse",
		"beträge": "betrage",
		"über":    "uber",
		"öl":      "ol",
		"plain":   "plain",
	} {
		if got := p.fold(in); got != want {
			t.Errorf("fold(%q) = %q, want %q", in, got, want)
		}
	}

	en, err := newSearchProfile([]string{"en"})
	if err != nil {
		t.Fatal(err)
	}
	if got := en.fold("straße"); got != "straße" {
		t.Errorf("English profile must not fold, fold(%q) = %q", "straße", got)
	}
}

// TestLanguageProfileTables guards the rules every profile table must follow,
// so that a new language can be added as one table plus its tests.
func TestLanguageProfileTables(t *testing.T) {
	codes := SupportedSearchLanguages()
	if !slices.IsSorted(codes) || len(codes) != len(languageProfiles) {
		t.Fatalf("SupportedSearchLanguages() = %v, want all profile codes sorted", codes)
	}
	for _, code := range codes {
		p := languageProfiles[code]
		for i := 1; i < len(p.endings); i++ {
			if utf8.RuneCountInString(p.endings[i].suffix) > utf8.RuneCountInString(p.endings[i-1].suffix) {
				t.Errorf("%s: ending %q comes after shorter ending %q; list endings longest first", code, p.endings[i].suffix, p.endings[i-1].suffix)
			}
		}
		for _, e := range p.endings {
			if e.suffix == "" {
				t.Errorf("%s: empty ending", code)
			}
		}
		for _, w := range p.fillerWords {
			if toks := tokenize(w); len(toks) != 1 || toks[0] != w {
				t.Errorf("%s: filler word %q must be one lowercase token, tokenize gives %v", code, w, toks)
			}
		}
		if len(p.folding)%2 != 0 {
			t.Errorf("%s: folding must list pairs, got %d entries", code, len(p.folding))
		}
	}
}
