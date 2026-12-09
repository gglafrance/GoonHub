# Scene search: text modes, fields and syntax

The scene search (search page, search picker, smart playlist rules, profile custom lists,
homepage saved-search sections, triage queue) has one text box. Three choices sit right under
it, the same on desktop and on phones:

- **How the words match**: Smart, All words, Exact text;
- **Search in**: all fields, or some of Title, File name & path, Description, Actors, Tags,
  Studio;
- **?**: the search tips (modes and optional syntax, with examples).

Under them, the search shows how the text was understood (chips such as `title: "[MEN]"`,
`not trailer`) when the inline syntax is used, the parts it ignored, and a one-click hint when
another mode would do better. A search that finds nothing offers "Try Smart search" and "Search
all fields".

## Modes

| Mode | What matches | `[MEN]` | `men` | `s01e02` |
|---|---|---|---|---|
| **Smart** (default) | Meilisearch relevance search: typos (words of 5+ letters), the last word as a beginning, scenes with every word first, then fewer (the last plain words are dropped first; quoted phrases are never dropped) | the word `men` (brackets ignored; a text ending with a symbol is not a word beginning): `[MEN] Party`, `Men at work`, a description "men trailer" | `men`, and words starting with it: `mentor`, `menu`, `mens` | loose: `S01E02`, also `S01E03` (the tokens `s`, `01`, `e`, `02*`) |
| **All words** | every word as a **whole word**: no typo, no beginning, any order, in any searched field | the whole word `men` only (not `mentor`) | same | `S01E02` exactly (adjacent tokens) |
| **Exact text** | the **literal text**, symbols included, case-insensitive substring (PostgreSQL `ILIKE`) | `[MEN]` with its brackets | the substring `men`: also `mentor`, `women` | the substring `s01e02` |

`title:"[MEN]" -trailer`: the title contains `[MEN]` (Smart / All words: the word `men` in the
title; Exact text: the literal `[MEN]`) and no searched field contains `trailer`.

All words and the exclusions are Meilisearch phrases: Meilisearch v1.33 matches a quoted term
as whole words, with no typo and no prefix (verified by
`internal/core/search_text_integration_test.go` against a real Meilisearch). Symbols are never
indexed by Meilisearch (`[MEN]` is the word `men`, `x264-HD` the words `x264 hd`): only Exact text
finds them, which is what the hint offers ("Searching for the exact text "[MEN]"? Switch to
Exact text") when a term of a Smart or All words query has punctuation or symbols (apostrophes
and commas aside).

The old match types are still read everywhere (URLs, saved searches, smart playlists, profile
lists): `broad` and `frequency` are Smart, `strict` is All words. Stored criteria are not
migrated: they are mapped when read (`searchquery.ParseMode` on the server,
`normalizeSearchMode` in the UI) and saved again with the new names (`core.NormalizeTextFilters`;
Smart is stored as no value).

## Fields ("Search in")

| Field | Meilisearch attributes | Exact text (PostgreSQL) |
|---|---|---|
| Title | `title` | `scenes.title` |
| File name & path | `original_filename`, `alternative_titles`, `path` | `scenes.original_filename`, `scenes.stored_path`, `scene_alternative_titles.title` |
| Description | `description` | `scenes.description` |
| Actors | `actors`, `actor_aliases` | `actors.name` and `actors.aliases` of the scene's actors |
| Tags | `tag_names` | `tags.name` of the scene's tags |
| Studio | `studio` | `scenes.studio` |

Studio became searchable with this feature (appended to the Meilisearch searchable attributes;
the setting is applied at startup by `EnsureIndex`, Meilisearch then re-indexes in the
background; the documents already carry the studio, no GoonHub reindex is needed).

**Permission**: users without `files:view_paths` never search the file field. The server drops
it from "Search in" (only File asked: the content fields), ignores `file:` terms (listed as
ignored under the box) and searches the other fields only, in every mode. The UI hides the
field and the `file:` tip. No new permission.

## Inline syntax (optional, every mode)

| Syntax | Meaning |
|---|---|
| `"big party"` | these words together, in this order (Exact text: this literal text) |
| `-trailer`, `-"behind the scenes"` | leave out the scenes containing it (in the searched fields) |
| `title:x`, `file:x` (`filename:`, `path:`), `desc:x` (`description:`), `actor:x` (`actors:`), `tag:x` (`tags:`), `studio:x` | search the next word or quoted text in that field only, whatever "Search in" says; case-insensitive prefix, the value must follow the colon (`title: x` is the word `title:`); unknown prefixes are plain text (`http://x`) |
| `a OR b` | either one; `OR` in capitals, joining the word or quoted text right before and after it (`a OR b OR c` is one group). At an end or doubled it is the word "OR"; next to an exclusion it is ignored (`a OR -b` is `a -b`) |

- An unclosed quote runs to the end (`"big par` while typing); `\"` is a quote inside quotes.
- **Exact text**: words typed one after the other (no quote, prefix, dash or OR) are one literal
  text: `Big Party [MEN]` must appear as is (runs of spaces count as one). Quotes group a text
  that would otherwise be syntax: `"-HD"`, `"OR"`, `"title:x"`. A query made of a single
  exclusion (`-HD`) gets the hint `Search "-HD"`.
- Limits: 500 characters, 16 clauses, 32 terms; the rest is ignored and listed as such.

## Implementation

- `internal/searchquery`: the only parser (`Parse`, `ParseMode`, `ParseScope`), pure and table
  tested. Clauses are ANDed; a clause is one term or an OR group; an excluded clause has one
  term.
- `core.ResolveTextSearch` (`core/search_text.go`): mode, effective scope for the user, file
  terms dropped without permission, hint. `SearchService.SearchIDs` resolves the text of every
  search from `SceneSearchParams.Query`, `MatchMode`, `SearchIn`, `HideFilePaths`: every caller
  (handler, homepage sections, smart playlists, custom lists, explorer folder search) gets the
  same behavior.
- **Smart / All words** (`planMeili`): the clauses searched in the main attribute set (the scope,
  or the field of the first prefixed term when every positive term has a prefix) form one
  Meilisearch query (`matchingStrategy` `last` for Smart, `all` for All words;
  `attributesToSearchOn` for the scope). The other clauses (another field, OR groups) are
  evaluated as sets of IDs, one Meilisearch search per term (every hit, ids only, with the same
  filters): positive sets pre-filter the search like the user filters (`SceneIDs`), excluded
  ones are added to `ExcludeSceneIDs`. A set is capped at `maxTotalHits` hits per term.
- **Exact text** (`data.SceneTextRepository`): one SQL query of set operations; each clause is a
  `UNION` of an `ILIKE ... ESCAPE '\'` scan of the scene columns (one scan per term, OR of the
  columns) and of the joined tables (alternative titles, actors with aliases, tags), restricted
  to live scenes; clauses are `INTERSECT`ed, exclusions `EXCEPT`ed. `%`, `_` and `\` of the text
  are escaped (`data.LikeContains`). The matching IDs pre-filter a Meilisearch search without
  query, so every filter, sort, page, permission and the hiding of trashed scenes apply as usual.
  Exclusions only: the matching scenes go to `ExcludeSceneIDs`. Not accent-insensitive
  (`unaccent` is not used).
- **Exact relevance** (sort "Relevance"): a second query orders the matches by
  `CASE title ILIKE -> 0, file name / path / alternative title -> 1, else 2` summed over the
  unprefixed terms (fields outside the scope do not count), then newest first, then id; the
  search fetches every match that passes the filters (`FetchAllIDs`) and pages them in that
  order (`rankPage`). Other sorts are done by Meilisearch.
- **Migration 135**: `CREATE EXTENSION IF NOT EXISTS pg_trgm` and trigram GIN indexes on
  `scenes.title`, `original_filename`, `stored_path`, `description`, `studio` (partial on live
  scenes) and `scene_alternative_titles.title`. If the extension cannot be created the
  migration logs a NOTICE and skips the indexes: Exact text still works, with sequential scans.
  Actors and tags are small tables, not indexed.
- **API**: `GET /scenes` takes `match_type` (`smart`, `words`, `exact`; old values accepted) and
  `search_in` (comma-separated `title,file,description,actors,tags,studio`), and returns
  `text_query`: `mode`, `search_in` (effective), `all_fields`, `uses_syntax`, `clauses`
  (`terms` with `field`, `text`, `quoted`; `exclude`), `ignored`, `hint` (`kind` `exact` or
  `quote`, `text`, `query`). Saved criteria (`saved_searches.filters`, smart playlist rules,
  custom lists) store `match_type` and `search_in`.
- **UI**: `components/search/text/` (`Options`: `ModeSwitch`, `FieldsMenu`, `SyntaxHelp`;
  `Feedback`: understood chips, ignored parts, hint; `Loosen`: empty results), included by
  `SearchBar`, so the search page, the picker, the smart playlist editor and the custom list
  editor all have them. State in the search stores (`matchType`, `searchIn`, `textQuery`) and in
  the URL (`match_type`, `search_in`, `utils/searchUrlState.ts`); pure logic in
  `utils/searchText.ts` (bun tested).

## Performance (100,000 generated scenes, PostgreSQL 18, warm cache)

Exact text, all fields (one query, ms of execution):

| Text | Matches | Time |
|---|---|---|
| a rare text (`ccb0eea8`) | 3 | 8-14 ms |
| `1080p` | 10,000 | 30 ms |
| `[MEN]` | 8,333 | 45-100 ms |
| `[MEN]` + a second text (INTERSECT) | | 90-180 ms |
| a phrase and an exclusion (EXCEPT) | 4,167 | 43 ms |
| `.mp4` (90% of the library) | 90,000 | 175-200 ms |
| `hd` (2 characters: no trigram, sequential scans) | 8,334 | 270 ms |
| title only, `[MEN]` / a rare text | | 14 ms / 0.2 ms |

Relevance order of 8,333 matches: 80 ms. Meilisearch (95,000 documents): the `id IN [...]`
pre-filter of 5,000 ids costs ~6 ms, of 90,000 ids ~100 ms; an ID set of a term with 21,000 hits
~250 ms.

## Other text searches

These have their own box and are not changed: marker search (picker Markers tab, markers page:
label or scene title, SQL `ILIKE`), actors and studios pages (name or alias), trash, copies,
audit log, torrents. The explorer folder search and the command palette call the scene search
without a mode: Smart, with the inline syntax.
