// Discord webhooks (Settings > Webhooks): editor state, event grouping and the rendering
// helpers of the live embed preview. Tests in web/tests/webhooks.test.ts.
import type {
    Webhook,
    WebhookEventCategory,
    WebhookEventFilter,
    WebhookEventType,
    WebhookFilterName,
    WebhookImageMode,
    WebhookInput,
} from '~/types/webhooks';

export function emptyWebhookInput(digestMinutes = 10): WebhookInput {
    return {
        name: '',
        url: '',
        enabled: true,
        events: [],
        filters: {},
        mention: '',
        username: '',
        avatar_url: '',
        digest_minutes: digestMinutes,
        image_mode: 'off',
    };
}

/** Editor state of an existing webhook (the URL is never known: left empty = unchanged). */
export function webhookToInput(w: Webhook): WebhookInput {
    return {
        name: w.name,
        url: '',
        enabled: w.enabled,
        events: [...w.events],
        filters: JSON.parse(JSON.stringify(w.filters ?? {})) as Record<string, WebhookEventFilter>,
        mention: w.mention,
        username: w.username,
        avatar_url: w.avatar_url,
        digest_minutes: w.digest_minutes,
        image_mode: w.image_mode ?? 'off',
    };
}

/** The image modes of a webhook, as offered in the editor. */
export const WEBHOOK_IMAGE_MODES: readonly {
    value: WebhookImageMode;
    label: string;
    hint: string;
}[] = [
    { value: 'off', label: 'No images', hint: 'Text only' },
    {
        value: 'thumbnail',
        label: 'Thumbnail',
        hint: 'A small cover on the right of the message',
    },
    {
        value: 'large',
        label: 'Large',
        hint: 'Large covers under the message, up to 4 for a digest',
    },
];

/** Whether an embed image is a file attached to the message (a placeholder in the preview). */
export function isAttachedImage(url: string | undefined): boolean {
    return Boolean(url?.startsWith('attachment://'));
}

export interface WebhookEventGroup {
    category: WebhookEventCategory;
    events: WebhookEventType[];
}

/** Event types grouped by category, in catalog order (empty groups left out). */
export function groupWebhookEvents(
    events: readonly WebhookEventType[],
    categories: readonly WebhookEventCategory[],
): WebhookEventGroup[] {
    return categories
        .map((category) => ({
            category,
            events: events.filter((e) => e.category === category.key),
        }))
        .filter((g) => g.events.length > 0);
}

export function supportsFilter(type: WebhookEventType | undefined, f: WebhookFilterName): boolean {
    return Boolean(type?.filters?.includes(f));
}

/** Adds or removes an event type (its filter goes with it). */
export function toggleWebhookEvent(input: WebhookInput, key: string): WebhookInput {
    if (input.events.includes(key)) {
        const filters = Object.fromEntries(
            Object.entries(input.filters).filter(([k]) => k !== key),
        );
        return { ...input, events: input.events.filter((e) => e !== key), filters };
    }
    return { ...input, events: [...input.events, key] };
}

/** Sets one field of an event type's filter. */
export function setWebhookFilter<K extends keyof WebhookEventFilter>(
    input: WebhookInput,
    key: string,
    field: K,
    value: WebhookEventFilter[K],
): WebhookInput {
    const current = { ...(input.filters[key] ?? {}) };
    current[field] = value;
    return { ...input, filters: { ...input.filters, [key]: current } };
}

/** Splits a comma or newline separated list ("scan:*, scene:trashed"). */
export function splitList(text: string): string[] {
    return [
        ...new Set(
            text
                .split(/[\n,]/)
                .map((s) => s.trim())
                .filter(Boolean),
        ),
    ];
}

/** What is missing before the webhook can be saved ('' = nothing). */
export function webhookInputProblem(input: WebhookInput, creating: boolean): string {
    if (!input.name.trim()) return 'Give the webhook a name';
    if (creating && !input.url.trim()) return 'Paste the Discord webhook URL';
    if (input.events.length === 0) return 'Pick at least one event';
    if (input.events.includes('audit.action')) {
        const f = input.filters['audit.action'] ?? {};
        if (!f.actions?.length && !f.categories?.length && !f.min_severity) {
            return 'Audit log actions: pick actions, categories or a minimum severity';
        }
    }
    if (input.events.includes('bus.event') && !input.filters['bus.event']?.types?.length) {
        return 'Live events: list the event types to send';
    }
    return '';
}

/** CSS color of a Discord embed color. */
export function discordColorHex(color: number): string {
    return `#${(color >>> 0).toString(16).padStart(6, '0').slice(-6)}`;
}

export interface DiscordSegment {
    text: string;
    href?: string;
}

/**
 * Splits a line of Discord markdown into text and links ([text](https://...)) and removes
 * the escapes, enough for the preview.
 */
export function discordSegments(line: string): DiscordSegment[] {
    const out: DiscordSegment[] = [];
    const re = /\[((?:\\.|[^\]\\])+)\]\((https?:\/\/[^)\s]+)\)/g;
    let last = 0;
    for (const m of line.matchAll(re)) {
        const index = m.index ?? 0;
        if (index > last) out.push({ text: unescapeDiscord(line.slice(last, index)) });
        out.push({ text: unescapeDiscord(m[1] ?? ''), href: m[2] });
        last = index + m[0].length;
    }
    if (last < line.length) out.push({ text: unescapeDiscord(line.slice(last)) });
    return out;
}

export function unescapeDiscord(text: string): string {
    return text.replace(/\\([\\*_`~|>[\]])/g, '$1').replace(/@\u200b/g, '@');
}

/** Status dot class of a webhook: off, auto-disabled, failing or fine. */
export function webhookHealthClass(w: Webhook): string {
    if (w.disabled_reason) return 'bg-lava';
    if (!w.enabled) return 'bg-white/20';
    if (w.consecutive_failures > 0) return 'bg-amber-400';
    return 'bg-emerald';
}
