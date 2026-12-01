import { describe, expect, test } from 'bun:test';
import {
    activeAuditFilterCount,
    auditActionsOf,
    auditActorLabel,
    auditDetailText,
    auditExportUrl,
    auditFilterParams,
    auditResourceLabel,
    auditResourceLink,
    auditSeverityClass,
    emptyAuditFilters,
} from '../app/utils/audit';
import type { AuditAction } from '../app/types/audit';

describe('auditFilterParams', () => {
    test('nothing set gives no parameter', () => {
        expect(auditFilterParams(emptyAuditFilters())).toEqual({});
    });

    test('maps every filter to its query parameter', () => {
        const f = {
            ...emptyAuditFilters(),
            q: '  trash ',
            actorId: '3',
            actorKind: 'user',
            category: 'trash',
            action: 'trash.empty',
            severity: 'critical' as const,
            resourceType: 'scene',
            resourceId: '12',
            failuresOnly: true,
            since: '2026-11-01',
            until: '2026-11-30',
        };
        expect(auditFilterParams(f)).toEqual({
            q: 'trash',
            actor_id: '3',
            actor_kind: 'user',
            category: 'trash',
            action: 'trash.empty',
            severity: 'critical',
            resource_type: 'scene',
            resource_id: '12',
            failures: 'true',
            since: '2026-11-01',
            until: '2026-11-30',
        });
        expect(activeAuditFilterCount(f)).toBe(9);
    });

    test('the export link carries the filters', () => {
        expect(auditExportUrl(emptyAuditFilters())).toBe('/api/v1/audit/export');
        expect(
            auditExportUrl({ ...emptyAuditFilters(), category: 'auth', failuresOnly: true }),
        ).toBe('/api/v1/audit/export?category=auth&failures=true');
    });
});

describe('labels', () => {
    test('actor', () => {
        expect(auditActorLabel({ actor_kind: 'system', actor_username: '' })).toBe('System');
        expect(auditActorLabel({ actor_kind: 'user', actor_username: 'alice' })).toBe('alice');
        expect(auditActorLabel({ actor_kind: 'anonymous', actor_username: 'bob' })).toBe('bob');
        expect(auditActorLabel({ actor_kind: 'anonymous', actor_username: '' })).toBe('Anonymous');
    });

    test('resource', () => {
        expect(
            auditResourceLabel({
                resource_type: 'scene',
                resource_id: '4',
                resource_label: 'Beach',
            }),
        ).toBe('Beach');
        expect(
            auditResourceLabel({
                resource_type: 'duplicate_group',
                resource_id: '9',
                resource_label: '',
            }),
        ).toBe('duplicate group #9');
        expect(auditResourceLabel({ resource_type: '', resource_id: '', resource_label: '' })).toBe(
            '',
        );
    });

    test('links stay inside the app', () => {
        expect(auditResourceLink({ resource_path: '/watch/4' })).toBe('/watch/4');
        expect(auditResourceLink({ resource_path: '//evil.example' })).toBeNull();
        expect(auditResourceLink({ resource_path: 'https://evil.example' })).toBeNull();
        expect(auditResourceLink({})).toBeNull();
    });

    test('severity colors and detail values', () => {
        expect(auditSeverityClass('critical')).toBe('bg-lava');
        expect(auditSeverityClass('whatever')).toBe('bg-white/30');
        expect(auditDetailText('x')).toBe('x');
        expect(auditDetailText(3)).toBe('3');
        expect(auditDetailText([1, 2])).toBe('[1,2]');
        expect(auditDetailText(null)).toBe('');
    });
});

describe('auditActionsOf', () => {
    const actions: AuditAction[] = [
        { key: 'tag.create', category: 'tag', label: 'Created a tag', severity: 'info' },
        { key: 'trash.empty', category: 'trash', label: 'Emptied the trash', severity: 'critical' },
    ];
    test('filters by category, all without one', () => {
        expect(auditActionsOf(actions, 'trash').map((a) => a.key)).toEqual(['trash.empty']);
        expect(auditActionsOf(actions, '')).toHaveLength(2);
    });
});
