---
type: Decision
title: Optional Language Profiles for Search
description: "Opt-in x-okf-memory-search-languages profiles add filler words, word endings, letter folding and compound matching to search, with exact matches still ranked first."
tags: [search, languages, stemming, compounds, bm25]
generated: { by: agent/cli, at: "2026-12-25T12:00:41Z" }
status: stable
---

# Optional Language Profiles for Search

## Context

Search matches whole words and, from four runes on, word beginnings (see [Unicode and Deterministic Search](search-tokenization.md)). Languages that change word endings or join words miss files: `deployments` does not find `deployment`, `Freigaben` does not find `Freigabe`, and `Betrag` does not find `Rechnungsbeträge` (#75).

## Decision

* A bundle turns on profiles in its root `index.md` with the extension key `x-okf-memory-search-languages: [en, de]`. No OKF spec change is needed. The key is parsed into `Bundle.SearchLanguages`, not into `Extra`.
* A profile is a plain Go table in `pkg/okf/search_language.go`: filler words ignored in queries, word endings removed from query terms (longest first, stem of at least four runes), letter folding applied to query terms and concept tokens (German `ä = a`, `ß = ss`), and a compound flag (German only).
* Match kinds and weights: a whole word or word beginning counts 1.0, the same word with another ending or letter variant 0.75, and a match inside a compound word 0.5. A compound match needs at least three runes before it, so `Rand` does not match `Brand`.
* Terms shorter than four runes keep the exact-match rule. DF and TF share one matching function (`searchField.count`).
* Unknown or empty language lists fail bundle loading, as `scopes` does. Bundles built in code with an unknown code make `SearchAdvanced` return an error.
* Each bundle uses its own setting. The composite vendor corpus uses the union of its bundles' languages, so BM25 statistics stay uniform across the layer.
* Derivational endings such as `-ung` are not removed, because `Rechnung` would then match `Rechner`.

## Consequences

* Without the setting, results and scores are unchanged.
* A further language is one table plus tests; `TestLanguageProfileTables` checks the table rules.
* Languages written without spaces are out of scope here; they need tokenizer changes (#74).
