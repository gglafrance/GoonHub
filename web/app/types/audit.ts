// Audit log (contract: docs/AUDIT_LOG.md).

export type AuditSeverity = 'info' | 'notice' | 'warning' | 'critical';
export type AuditStatus = 'success' | 'failure';
export type AuditActorKind = 'user' | 'system' | 'anonymous';
export type AuditScope = 'all' | 'own';

/** One entry of GET /api/v1/audit. */
export interface AuditEntry {
    id: number;
    created_at: string;
    actor_user_id: number | null;
    actor_username: string;
    actor_kind: AuditActorKind;
    action: string;
    category: string;
    severity: AuditSeverity;
    status: AuditStatus;
    resource_type: string;
    resource_id: string;
    /** Name of the resource when the action happened */
    resource_label: string;
    summary: string;
    details: Record<string, unknown>;
    http_method: string;
    http_route: string;
    http_status: number | null;
    ip: string;
    user_agent: string;
    request_id: string;
    action_label: string;
    /** App page of the resource, when it still exists */
    resource_path?: string;
    /** Set when the resource type can be looked up */
    resource_exists?: boolean;
    /** Current name of the resource when it changed since the action */
    resource_current_label?: string;
}

export interface AuditListResponse {
    data: AuditEntry[];
    pagination: { page: number; limit: number; total_items: number; total_pages: number };
    scope: AuditScope;
}

export interface AuditAction {
    key: string;
    category: string;
    label: string;
    severity: AuditSeverity;
}

export interface AuditCategory {
    key: string;
    label: string;
}

export interface AuditActorOption {
    user_id: number;
    username: string;
}

/** GET /api/v1/audit/facets */
export interface AuditFacets {
    scope: AuditScope;
    actions: AuditAction[];
    categories: AuditCategory[];
    actors: AuditActorOption[];
    can_export: boolean;
    retention_days: number;
    enabled: boolean;
}
