---
type: Decision
title: Optional Minimum Share of Matching Query Words
description: "Opt-in --min-match / min_match keeps only concepts that contain a given share of the distinct query words, without changing scores, order or --for-path results."
tags: [search, relevance, filter, bm25, mcp]
generated: { by: agent/cli, at: "2026-12-25T12:33:10Z" }
status: stable
---

# Optional Minimum Share of Matching Query Words

## Context

Query words are OR-combined (see [Unicode and Deterministic Search](search-tokenization.md)), so one shared word is enough for a hit. When a bundle has no answer, search still returns files, and an agent cannot tell these weak hits from good ones (#76).

## Decision

* `okf search --min-match <share>` and the MCP argument `min_match` (`SearchOptions.MinMatch`) keep only concepts that contain at least this share (0 to 1) of the distinct query words. The default 0 keeps every hit.
* A repeated query word counts once. A word counts as contained when its term score is above zero, so the share uses the same matching rule as DF and TF, including exact matching for terms under four runes.
* The option only filters: scores and order stay the same.
* It applies to text queries, also when combined with `--filter` or `--stale-within`. Concepts found through `--for-path` are never removed, because they carry the constraints and holds for that path.
* Values outside 0 to 1, NaN included, are rejected: exit code 1 on the CLI, `isError` over MCP, and an error from `SearchAdvanced` and `SearchLayered`. `SearchLayered` checks the value before any layer runs, because the user and system layers drop their own search errors.
* The name avoids `--min-score`, which `okf validate` and `okf restore` use for bundle quality.

## Rejected Alternatives

* A minimum BM25 score depends on the size and content of a bundle, so no single value fits all bundles (#46).
* Weighting rare words more strongly in the share lost more correct files in the model test described in #76.
