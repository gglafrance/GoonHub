/**
 * Text options of the scene search (docs/SEARCH.md): the matching mode, the fields searched
 * ("Search in"), and the display of how the server understood the text (`text_query` of
 * GET /scenes). The query itself is parsed by the server only.
 */

export type SearchMode = 'smart' | 'words' | 'exact';

export const SEARCH_MODES: {
    value: SearchMode;
    label: string;
    description: string;
    example: string;
}[] = [
    {
        value: 'smart',
        label: 'Smart',
        description: 'Forgiving: typos and word beginnings count, best matches first.',
        example: 'holiday finds "Holidays" and "holliday"',
    },
    {
        value: 'words',
        label: 'All words',
        description: 'Every word must be there as a whole word. No typo, any order.',
        example: 'men finds "Men at work", not "mentor"',
    },
    {
        value: 'exact',
        label: 'Exact text',
        description: 'The exact text, symbols included (not case sensitive).',
        example: '[MEN], S01E02, x264-HD, @site',
    },
];

/** match_type value -> mode; the old values keep working (broad, frequency: smart; strict: words). */
export function normalizeSearchMode(raw: unknown): SearchMode {
    const v = typeof raw === 'string' ? raw.trim().toLowerCase() : '';
    if (v === 'words' || v === 'strict') return 'words';
    if (v === 'exact') return 'exact';
    return 'smart';
}

export type SearchField = 'title' | 'file' | 'description' | 'actors' | 'tags' | 'studio';

export const SEARCH_FIELDS: { value: SearchField; label: string }[] = [
    { value: 'title', label: 'Title' },
    { value: 'file', label: 'File name & path' },
    { value: 'description', label: 'Description' },
    { value: 'actors', label: 'Actors' },
    { value: 'tags', label: 'Tags' },
    { value: 'studio', label: 'Studio' },
];

/**
 * search_in values -> the fields, known ones only, in display order, without duplicates; []
 * means every field (also when every field is listed). canSeeFiles: without files:view_paths
 * the file field is left out (the server ignores it anyway).
 */
export function normalizeSearchIn(raw: unknown, canSeeFiles = true): SearchField[] {
    const values = Array.isArray(raw) ? raw : typeof raw === 'string' ? raw.split(',') : [];
    const wanted = new Set(values.map((v) => String(v).trim().toLowerCase()));
    const fields = SEARCH_FIELDS.map((f) => f.value).filter(
        (f) => wanted.has(f) && (canSeeFiles || f !== 'file'),
    );
    const available = SEARCH_FIELDS.filter((f) => canSeeFiles || f.value !== 'file').length;
    return fields.length === available ? [] : fields;
}

/** Label of the "Search in" choice: "All fields", one field name, or "3 fields". */
export function searchInLabel(fields: readonly string[]): string {
    if (fields.length === 0) return 'All fields';
    if (fields.length === 1) {
        return SEARCH_FIELDS.find((f) => f.value === fields[0])?.label ?? fields[0]!;
    }
    return `${fields.length} fields`;
}

export function searchModeLabel(mode: SearchMode): string {
    return SEARCH_MODES.find((m) => m.value === mode)?.label ?? 'Smart';
}

/** How the server understood the text (GET /scenes `text_query`). */
export interface TextQueryTerm {
    field?: string;
    text: string;
    quoted?: boolean;
}
export interface TextQueryClause {
    terms: TextQueryTerm[];
    exclude?: boolean;
}
export interface TextQueryHint {
    kind: 'exact' | 'quote';
    text: string;
    query?: string;
}
export interface TextQueryInfo {
    mode: SearchMode;
    search_in: string[];
    all_fields: boolean;
    uses_syntax: boolean;
    clauses: TextQueryClause[];
    ignored?: string[];
    hint?: TextQueryHint;
}

const FIELD_PREFIX: Record<string, string> = {
    title: 'title',
    file: 'file',
    description: 'desc',
    actors: 'actor',
    tags: 'tag',
    studio: 'studio',
};

/** One understood condition, as shown in a chip. */
export interface TextQueryChip {
    label: string;
    exclude: boolean;
}

const termLabel = (t: TextQueryTerm, mode: SearchMode): string => {
    // Exact text and phrases are literal texts: quoted; other words as typed
    const text = mode === 'exact' || t.quoted || /\s/.test(t.text) ? `"${t.text}"` : t.text;
    return t.field ? `${FIELD_PREFIX[t.field] ?? t.field}: ${text}` : text;
};

/**
 * The chips of the understood text, shown under the box when the inline syntax is used:
 * `title: "[MEN]"`, `not: trailer`, `blonde or brunette`.
 */
export function textQueryChips(info: TextQueryInfo | null | undefined): TextQueryChip[] {
    if (!info || !info.uses_syntax) return [];
    return info.clauses.map((c) => {
        const terms = c.terms.map((t) => termLabel(t, info.mode)).join(' or ');
        return { label: c.exclude ? `not ${terms}` : terms, exclude: !!c.exclude };
    });
}

/** A one-click change offered when a search finds nothing. */
export interface LoosenSuggestion {
    kind: 'smart' | 'all_fields';
    label: string;
}

/** What to offer when a text search finds nothing: a looser mode, every field. */
export function loosenSuggestions(state: {
    query: string;
    mode: SearchMode;
    searchIn: readonly string[];
}): LoosenSuggestion[] {
    if (!state.query.trim()) return [];
    const out: LoosenSuggestion[] = [];
    if (state.mode !== 'smart') out.push({ kind: 'smart', label: 'Try Smart search' });
    if (state.searchIn.length > 0) out.push({ kind: 'all_fields', label: 'Search all fields' });
    return out;
}
