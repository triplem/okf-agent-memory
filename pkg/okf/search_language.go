package okf

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// SearchLanguagesKey is the root index.md extension key that turns on language
// profiles for search, for example `x-okf-memory-search-languages: [en, de]`.
// Without it, search matches words exactly as before.
const SearchLanguagesKey = "x-okf-memory-search-languages"

// Weights of the match kinds. A word that equals the query term or starts
// with it counts fully, as it does without profiles.
const (
	weightWord     = 1.0  // same word, or the word starts with the query term
	weightEnding   = 0.75 // same word with another ending or letter variant
	weightCompound = 0.5  // query term inside a longer compound word
)

// minWordPartRunes is the shortest query term that may match more than a whole
// word. Shorter terms such as "ci" or "log" need an exact match (#42).
const minWordPartRunes = 4

// minCompoundLeadRunes is the shortest word part that must come before a match
// inside a compound word, so "Rand" does not match "Brand".
const minCompoundLeadRunes = 3

// wordEnding is an ending that a profile removes before it compares words.
type wordEnding struct {
	suffix      string
	replacement string // appended after the suffix is removed, e.g. "ies" -> "y"
	notAfter    string // letters that keep the ending when they come right before it
}

// languageProfile is the search data of one language. Words reach it in
// lowercase and already folded.
type languageProfile struct {
	fillerWords []string     // ignored in queries
	endings     []wordEnding // longest first; the first one that leaves a long enough stem applies
	folding     []string     // old, new pairs; letter variants that count as equal
	compounds   bool         // the language joins words, so terms may match inside longer words
}

// languageProfiles lists the supported languages by ISO 639-1 code. A new
// language is one more table plus tests.
var languageProfiles = map[string]languageProfile{
	"de": {
		fillerWords: []string{
			"am", "an", "auf", "aus", "bei", "das", "dem", "den", "der", "des", "die",
			"ein", "eine", "einem", "einen", "einer", "eines", "für", "im", "in", "ist",
			"oder", "sind", "und", "vom", "von", "wann", "was", "welche", "welcher",
			"welches", "wie", "wo", "zu", "zum", "zur",
		},
		endings: []wordEnding{
			{suffix: "ern"},
			{suffix: "en"},
			{suffix: "er"},
			{suffix: "es"},
			{suffix: "e"},
			{suffix: "n"},
			{suffix: "s", notAfter: "s"},
		},
		folding:   []string{"ä", "a", "ö", "o", "ü", "u", "ß", "ss"},
		compounds: true,
	},
	"en": {
		fillerWords: []string{
			"a", "an", "and", "are", "as", "at", "be", "by", "for", "from", "how", "in",
			"is", "of", "on", "or", "that", "the", "this", "to", "what", "when", "where",
			"which", "with",
		},
		endings: []wordEnding{
			{suffix: "ies", replacement: "y"},
			{suffix: "ied", replacement: "y"},
			{suffix: "ing"},
			{suffix: "ed"},
			{suffix: "es"},
			{suffix: "s", notAfter: "siu"},
		},
	},
}

// SupportedSearchLanguages returns the codes accepted in x-okf-memory-search-languages, sorted.
func SupportedSearchLanguages() []string {
	return slices.Sorted(maps.Keys(languageProfiles))
}

// stripEnding removes the first listed ending that leaves a stem of at least
// minWordPartRunes runes. A word without such an ending is returned unchanged.
func (p languageProfile) stripEnding(word string) string {
	for _, e := range p.endings {
		stem, ok := strings.CutSuffix(word, e.suffix)
		if !ok {
			continue
		}
		if last, _ := utf8.DecodeLastRuneInString(stem); e.notAfter != "" && strings.ContainsRune(e.notAfter, last) {
			continue
		}
		stem += e.replacement
		if utf8.RuneCountInString(stem) < minWordPartRunes {
			continue
		}
		return stem
	}
	return word
}

// parseSearchLanguages validates the x-okf-memory-search-languages list of root index.md.
// Unknown codes fail bundle loading, as unknown scopes do.
func parseSearchLanguages(inline string, blockLines []string) ([]string, error) {
	rawItems, err := parseStrictList(SearchLanguagesKey, inline, blockLines)
	if err != nil {
		return nil, err
	}
	if len(rawItems) == 0 {
		return nil, fmt.Errorf("invalid %s in index.md: %s list cannot be empty", SearchLanguagesKey, SearchLanguagesKey)
	}
	var langs []string
	for _, raw := range rawItems {
		code := strings.ToLower(strings.TrimSpace(raw))
		if _, ok := languageProfiles[code]; !ok {
			return nil, fmt.Errorf("invalid search language %q in index.md (supported: %s)", raw, strings.Join(SupportedSearchLanguages(), ", "))
		}
		if !slices.Contains(langs, code) {
			langs = append(langs, code)
		}
	}
	return langs, nil
}

// mergeSearchLanguages returns the sorted union of two language lists.
func mergeSearchLanguages(a, b []string) []string {
	if len(b) == 0 {
		return a
	}
	out := slices.Clone(a)
	for _, code := range b {
		if !slices.Contains(out, code) {
			out = append(out, code)
		}
	}
	slices.Sort(out)
	return out
}

// searchProfile combines the active language profiles of one search.
// A nil *searchProfile means profiles are off.
type searchProfile struct {
	languages   []languageProfile
	fillerWords map[string]bool
	folder      *strings.Replacer
	foldASCII   bool // some folding rule starts with an ASCII letter
	compounds   bool
}

func newSearchProfile(codes []string) (*searchProfile, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	sorted := make([]string, 0, len(codes))
	for _, raw := range codes {
		code := strings.ToLower(strings.TrimSpace(raw))
		if _, ok := languageProfiles[code]; !ok {
			return nil, fmt.Errorf("invalid search language %q (supported: %s)", raw, strings.Join(SupportedSearchLanguages(), ", "))
		}
		if !slices.Contains(sorted, code) {
			sorted = append(sorted, code)
		}
	}
	slices.Sort(sorted)

	p := &searchProfile{fillerWords: make(map[string]bool)}
	var folding []string
	for _, code := range sorted {
		lp := languageProfiles[code]
		p.languages = append(p.languages, lp)
		for _, w := range lp.fillerWords {
			p.fillerWords[w] = true
		}
		folding = append(folding, lp.folding...)
		for i := 0; i < len(lp.folding); i += 2 {
			if lp.folding[i] != "" && lp.folding[i][0] < utf8.RuneSelf {
				p.foldASCII = true
			}
		}
		p.compounds = p.compounds || lp.compounds
	}
	if len(folding) > 0 {
		p.folder = strings.NewReplacer(folding...)
	}
	return p, nil
}

func (p *searchProfile) fold(s string) string {
	if p == nil || p.folder == nil || (!p.foldASCII && isASCII(s)) {
		return s
	}
	return p.folder.Replace(s)
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// dropFillerWords removes filler words from query tokens. A query of filler
// words only is kept as typed.
func (p *searchProfile) dropFillerWords(tokens []string) []string {
	if p == nil {
		return tokens
	}
	kept := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if !p.fillerWords[t] {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		return tokens
	}
	return kept
}

// queryTerm is one query token prepared for matching.
type queryTerm struct {
	text      string   // lowercase token as typed
	wholeWord bool     // shorter than minWordPartRunes: exact match only
	forms     []string // folded forms with and without ending; empty when profiles are off
	compounds bool     // forms may also match inside compound words
}

func (p *searchProfile) queryTerm(text string) queryTerm {
	q := queryTerm{text: text, wholeWord: utf8.RuneCountInString(text) < minWordPartRunes}
	if p == nil || q.wholeWord {
		return q
	}
	folded := p.fold(text)
	q.forms = []string{folded}
	for _, lp := range p.languages {
		if stem := lp.stripEnding(folded); !slices.Contains(q.forms, stem) {
			q.forms = append(q.forms, stem)
		}
	}
	q.compounds = p.compounds
	return q
}

// weight rates how well token matches the term; folded is the token after
// letter folding. Without profiles it is the rule of #42: exact match, or a
// word beginning from four runes on.
func (q queryTerm) weight(token, folded string) float64 {
	if q.wholeWord {
		if token == q.text {
			return weightWord
		}
		return 0
	}
	if strings.HasPrefix(token, q.text) {
		return weightWord
	}
	for _, f := range q.forms {
		if strings.HasPrefix(folded, f) {
			return weightEnding
		}
	}
	if q.compounds {
		for _, f := range q.forms {
			if i := strings.LastIndex(folded, f); i > 0 && utf8.RuneCountInString(folded[:i]) >= minCompoundLeadRunes {
				return weightCompound
			}
		}
	}
	return 0
}

// searchField holds the tokens of one concept field and their folded forms.
type searchField struct {
	tokens []string
	folded []string
}

func (p *searchProfile) field(s string) searchField {
	tokens := tokenize(s)
	f := searchField{tokens: tokens, folded: tokens}
	copied := false
	for i, t := range tokens {
		folded := p.fold(t)
		if folded == t {
			continue
		}
		if !copied {
			f.folded = slices.Clone(tokens) // share the slice until a token changes
			copied = true
		}
		f.folded[i] = folded
	}
	return f
}

// count sums the match weights of the term over the field. DF and TF both use
// it, so they always share one matching rule.
func (f searchField) count(q queryTerm) float64 {
	n := 0.0
	for i, t := range f.tokens {
		n += q.weight(t, f.folded[i])
	}
	return n
}
