// Discord webhooks (contract: docs/WEBHOOKS.md).
import type { AuditAction, AuditCategory, AuditSeverity } from '~/types/audit';

/** Images attached to the messages: none, a thumbnail on the right, or large images. */
export type WebhookImageMode = 'off' | 'thumbnail' | 'large';

export type WebhookSeverity = 'info' | 'success' | 'notice' | 'warning' | 'critical';
export type WebhookFilterName =
    | 'only_failures'
    | 'min_count'
    | 'min_severity'
    | 'actions'
    | 'categories'
    | 'types';

/** Per event type filter (only the fields the type supports are kept by the server). */
export interface WebhookEventFilter {
    only_failures?: boolean;
    min_count?: number;
    min_severity?: '' | AuditSeverity;
    actions?: string[];
    categories?: string[];
    types?: string[];
}

export interface WebhookEventType {
    key: string;
    category: string;
    label: string;
    description: string;
    severity: WebhookSeverity;
    digest: boolean;
    filters: WebhookFilterName[] | null;
}

export interface WebhookEventCategory {
    key: string;
    label: string;
}

/** A webhook as the API shows it: the URL is never returned, only masked. */
export interface Webhook {
    id: number;
    name: string;
    kind: string;
    enabled: boolean;
    events: string[];
    filters: Record<string, WebhookEventFilter>;
    mention: string;
    username: string;
    avatar_url: string;
    digest_minutes: number;
    image_mode: WebhookImageMode;
    created_by: number | null;
    created_at: string;
    updated_at: string;
    /** Set when the webhook was turned off automatically (404/401 from Discord) */
    disabled_reason: string;
    disabled_at: string | null;
    consecutive_failures: number;
    last_success_at: string | null;
    last_failure_at: string | null;
    url_masked: string;
    queue_length: number;
}

/** Body of POST and PUT. On update, an empty url keeps the stored one. */
export interface WebhookInput {
    name: string;
    url: string;
    enabled: boolean;
    events: string[];
    filters: Record<string, WebhookEventFilter>;
    mention: string;
    username: string;
    avatar_url: string;
    digest_minutes: number;
    image_mode: WebhookImageMode;
}

export interface WebhookListResponse {
    webhooks: Webhook[];
    catalog: {
        events: WebhookEventType[];
        categories: WebhookEventCategory[];
        audit_actions: AuditAction[];
        audit_categories: AuditCategory[];
    };
    enabled: boolean;
    links_enabled: boolean;
    /** webhooks.include_images: false = no image is ever sent */
    images_enabled: boolean;
    can_manage: boolean;
    max_webhooks: number;
}

export interface WebhookDelivery {
    id: number;
    webhook_id: number;
    event_type: string;
    title: string;
    status: 'success' | 'failed';
    http_status: number | null;
    attempts: number;
    error: string;
    duration_ms: number;
    test: boolean;
    created_at: string;
}

export interface WebhookTestResult {
    ok: boolean;
    http_status?: number;
    error?: string;
    duration_ms: number;
}

/** An embed of a Discord message. Images are "attachment://<file>" (attached) or URLs. */
export interface DiscordEmbed {
    title?: string;
    description?: string;
    url?: string;
    color: number;
    fields?: { name: string; value: string; inline: boolean }[];
    timestamp?: string;
    footer?: { text: string };
    thumbnail?: { url: string };
    image?: { url: string };
}

/** A Discord message (POST /admin/webhooks/preview), rendered by the live preview. */
export interface DiscordPayload {
    content?: string;
    username?: string;
    avatar_url?: string;
    embeds: DiscordEmbed[];
}
