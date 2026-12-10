import { describe, expect, test } from 'bun:test';
import {
    discordColorHex,
    discordSegments,
    emptyWebhookInput,
    isAttachedImage,
    groupWebhookEvents,
    setWebhookFilter,
    splitList,
    supportsFilter,
    toggleWebhookEvent,
    unescapeDiscord,
    webhookHealthClass,
    webhookInputProblem,
    webhookToInput,
    WEBHOOK_IMAGE_MODES,
} from '../app/utils/webhooks';
import type { Webhook, WebhookEventType } from '../app/types/webhooks';

const events: WebhookEventType[] = [
    {
        key: 'scenes.added',
        category: 'library',
        label: 'New scenes',
        description: '',
        severity: 'success',
        digest: true,
        filters: ['min_count'],
    },
    {
        key: 'audit.action',
        category: 'advanced',
        label: 'Audit',
        description: '',
        severity: 'info',
        digest: false,
        filters: ['actions', 'categories', 'min_severity', 'only_failures'],
    },
    {
        key: 'system.started',
        category: 'system',
        label: 'Started',
        description: '',
        severity: 'info',
        digest: false,
        filters: null,
    },
];

const webhook = (over: Partial<Webhook> = {}): Webhook => ({
    id: 1,
    name: 'admins',
    kind: 'discord',
    enabled: true,
    events: ['audit.action'],
    filters: { 'audit.action': { categories: ['trash'] } },
    mention: '',
    username: '',
    avatar_url: '',
    digest_minutes: 10,
    image_mode: 'large',
    created_by: null,
    created_at: '',
    updated_at: '',
    disabled_reason: '',
    disabled_at: null,
    consecutive_failures: 0,
    last_success_at: null,
    last_failure_at: null,
    url_masked: 'https://discord.com/api/webhooks/1/••••abcd',
    queue_length: 0,
    ...over,
});

describe('editor state', () => {
    test('an existing webhook never carries its URL, filters are copied', () => {
        const w = webhook();
        const input = webhookToInput(w);
        expect(input.url).toBe('');
        input.filters['audit.action']!.categories!.push('auth');
        expect(w.filters['audit.action']!.categories).toEqual(['trash']);
    });

    test('the image mode is kept, off by default', () => {
        expect(webhookToInput(webhook()).image_mode).toBe('large');
        expect(emptyWebhookInput().image_mode).toBe('off');
        expect(WEBHOOK_IMAGE_MODES.map((m) => m.value)).toEqual(['off', 'thumbnail', 'large']);
    });

    test('attached images are told from external ones', () => {
        expect(isAttachedImage('attachment://scene-1.webp')).toBe(true);
        expect(isAttachedImage('https://cdn.example/a.jpg')).toBe(false);
        expect(isAttachedImage(undefined)).toBe(false);
    });

    test('toggling an event drops its filter', () => {
        let input = { ...emptyWebhookInput(), events: ['audit.action'] };
        input = setWebhookFilter(input, 'audit.action', 'min_severity', 'warning');
        expect(input.filters['audit.action']).toEqual({ min_severity: 'warning' });
        input = toggleWebhookEvent(input, 'audit.action');
        expect(input.events).toEqual([]);
        expect(input.filters['audit.action']).toBeUndefined();
        input = toggleWebhookEvent(input, 'scenes.added');
        expect(input.events).toEqual(['scenes.added']);
    });

    test('problems before saving', () => {
        const base = {
            ...emptyWebhookInput(),
            name: 'x',
            url: 'https://d',
            events: ['scenes.added'],
        };
        expect(webhookInputProblem(base, true)).toBe('');
        expect(webhookInputProblem({ ...base, name: ' ' }, true)).toContain('name');
        expect(webhookInputProblem({ ...base, url: '' }, true)).toContain('URL');
        expect(webhookInputProblem({ ...base, url: '' }, false)).toBe('');
        expect(webhookInputProblem({ ...base, events: [] }, true)).toContain('event');
        expect(webhookInputProblem({ ...base, events: ['audit.action'] }, true)).toContain('Audit');
        expect(
            webhookInputProblem(
                {
                    ...base,
                    events: ['audit.action'],
                    filters: { 'audit.action': { min_severity: 'critical' } },
                },
                true,
            ),
        ).toBe('');
        expect(webhookInputProblem({ ...base, events: ['bus.event'] }, true)).toContain('Live');
    });

    test('splitList trims, dedupes and accepts commas and newlines', () => {
        expect(splitList(' scan:*, scene:trashed\nscan:* ,,')).toEqual(['scan:*', 'scene:trashed']);
    });
});

describe('catalog helpers', () => {
    test('groups follow the category order and skip empty ones', () => {
        const groups = groupWebhookEvents(events, [
            { key: 'system', label: 'System' },
            { key: 'library', label: 'Library' },
            { key: 'security', label: 'Security' },
        ]);
        expect(groups.map((g) => g.category.key)).toEqual(['system', 'library']);
    });

    test('supported filters', () => {
        expect(supportsFilter(events[0], 'min_count')).toBe(true);
        expect(supportsFilter(events[0], 'actions')).toBe(false);
        expect(supportsFilter(events[2], 'min_count')).toBe(false);
        expect(supportsFilter(undefined, 'min_count')).toBe(false);
    });

    test('health dot', () => {
        expect(webhookHealthClass(webhook({ disabled_reason: 'gone', enabled: false }))).toBe(
            'bg-lava',
        );
        expect(webhookHealthClass(webhook({ enabled: false }))).toBe('bg-white/20');
        expect(webhookHealthClass(webhook({ consecutive_failures: 2 }))).toBe('bg-amber-400');
        expect(webhookHealthClass(webhook())).toBe('bg-emerald');
    });
});

describe('preview rendering', () => {
    test('embed colors', () => {
        expect(discordColorHex(0xff4d4d)).toBe('#ff4d4d');
        expect(discordColorHex(0x10b981)).toBe('#10b981');
        expect(discordColorHex(0)).toBe('#000000');
    });

    test('links and escapes', () => {
        expect(discordSegments('• [One \\*bold\\*](https://hub.example/watch/1) and more')).toEqual(
            [
                { text: '• ' },
                { text: 'One *bold*', href: 'https://hub.example/watch/1' },
                { text: ' and more' },
            ],
        );
        expect(discordSegments('• plain')).toEqual([{ text: '• plain' }]);
        // only http(s) links become links
        expect(discordSegments('[x](javascript:alert(1))')).toEqual([
            { text: '[x](javascript:alert(1))' },
        ]);
        expect(unescapeDiscord('a\\_b @\u200bhere')).toBe('a_b @here');
    });
});
