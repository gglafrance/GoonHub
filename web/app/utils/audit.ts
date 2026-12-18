// Audit log (Settings > Audit log): filter state -> API query, labels and styles.
// Tests in web/tests/audit.test.ts.
import type { AuditAction, AuditEntry, AuditSeverity } from '~/types/audit';

export interface AuditFilterState {
    /** Text matched on the summary, resource name, username, action and IP */
    q: string;
    /** Actor user ID ('' = anyone) */
    actorId: string;
    /** '' any, 'user', 'system' or 'anonymous' */
    actorKind: string;
    category: string;
    action: string;
    severity: '' | AuditSeverity;
    resourceType: string;
    resourceId: string;
    failuresOnly: boolean;
    /** Date bounds, YYYY-MM-DD, inclusive ('' = no bound) */
    since: string;
    until: string;
}

export function emptyAuditFilters(): AuditFilterState {
    return {
        q: '',
        actorId: '',
        actorKind: '',
        category: '',
        action: '',
        severity: '',
        resourceType: '',
        resourceId: '',
        failuresOnly: false,
        since: '',
        until: '',
    };
}

/** Query parameters of GET /audit and /audit/export for the filters (unset ones left out). */
export function auditFilterParams(f: AuditFilterState): Record<string, string> {
    const out: Record<string, string> = {};
    const q = f.q.trim();
    if (q) out.q = q;
    if (f.actorId) out.actor_id = f.actorId;
    if (f.actorKind) out.actor_kind = f.actorKind;
    if (f.category) out.category = f.category;
    if (f.action) out.action = f.action;
    if (f.severity) out.severity = f.severity;
    if (f.resourceType) out.resource_type = f.resourceType;
    if (f.resourceId) out.resource_id = f.resourceId;
    if (f.failuresOnly) out.failures = 'true';
    if (f.since) out.since = f.since;
    if (f.until) out.until = f.until;
    return out;
}

/** Number of filters set (the search text excluded), for the "Filters (n)" badge. */
export function activeAuditFilterCount(f: AuditFilterState): number {
    const keys: (keyof AuditFilterState)[] = [
        'actorId',
        'actorKind',
        'category',
        'action',
        'severity',
        'resourceType',
        'since',
        'until',
    ];
    return keys.filter((k) => Boolean(f[k])).length + (f.failuresOnly ? 1 : 0);
}

/** Actions of a category ('' = all), in catalog order. */
export function auditActionsOf(actions: readonly AuditAction[], category: string): AuditAction[] {
    return category ? actions.filter((a) => a.category === category) : [...actions];
}

/** Who did it: the username, "System" or "Anonymous". */
export function auditActorLabel(entry: Pick<AuditEntry, 'actor_kind' | 'actor_username'>): string {
    if (entry.actor_kind === 'system') return 'System';
    if (entry.actor_username) return entry.actor_username;
    return 'Anonymous';
}

/** What it was about: the name snapshot, else "type #id" ('' without resource). */
export function auditResourceLabel(
    entry: Pick<AuditEntry, 'resource_type' | 'resource_id' | 'resource_label'>,
): string {
    if (entry.resource_label) return entry.resource_label;
    if (entry.resource_type && entry.resource_id) {
        return `${entry.resource_type.replace(/_/g, ' ')} #${entry.resource_id}`;
    }
    return '';
}

/** App link of the resource when it still exists (internal paths only). */
export function auditResourceLink(entry: Pick<AuditEntry, 'resource_path'>): string | null {
    const path = entry.resource_path;
    return path && path.startsWith('/') && !path.startsWith('//') ? path : null;
}

/** Dot color class of a severity. */
export function auditSeverityClass(severity: AuditSeverity | string): string {
    switch (severity) {
        case 'critical':
            return 'bg-lava';
        case 'warning':
            return 'bg-amber-400';
        case 'notice':
            return 'bg-sky-400';
        default:
            return 'bg-white/30';
    }
}

/** Text of a details value: strings as is, the rest as compact JSON. */
export function auditDetailText(value: unknown): string {
    if (value === null || value === undefined) return '';
    if (typeof value === 'string') return value;
    if (typeof value === 'number' || typeof value === 'boolean') return String(value);
    try {
        return JSON.stringify(value);
    } catch {
        return String(value);
    }
}

/** URL of the CSV export of the filters (a plain link: the auth cookie goes with it). */
export function auditExportUrl(f: AuditFilterState): string {
    const qs = new URLSearchParams(auditFilterParams(f)).toString();
    return `/api/v1/audit/export${qs ? `?${qs}` : ''}`;
}
