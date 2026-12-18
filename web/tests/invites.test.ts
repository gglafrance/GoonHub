import { describe, expect, test } from 'bun:test';
import {
    defaultExpiryPreset,
    expiryPresets,
    formatSeconds,
    inviteErrorState,
    inviteLink,
    inviteUsesLabel,
    isFinalInviteError,
    passwordProblems,
    usernameProblem,
} from '../app/utils/invites';
import type { PasswordPolicy } from '../app/types/invites';

const DAY = 86400;

describe('inviteLink', () => {
    test('builds the public page URL of a code', () => {
        expect(inviteLink('https://hub.example', 'abc_-9')).toBe(
            'https://hub.example/invite/abc_-9',
        );
        expect(inviteLink('https://hub.example/', 'x')).toBe('https://hub.example/invite/x');
    });
});

describe('expiryPresets', () => {
    test('without a limit, every preset including never', () => {
        const presets = expiryPresets(0, false);
        expect(presets.some((p) => p.seconds === null)).toBe(true);
        expect(presets.some((p) => p.seconds === 365 * DAY)).toBe(true);
    });

    test('with a limit: only presets within it, never excluded', () => {
        const presets = expiryPresets(30 * DAY, false);
        expect(presets.some((p) => p.seconds === null)).toBe(false);
        expect(Math.max(...presets.map((p) => p.seconds ?? 0))).toBe(30 * DAY);
    });

    test('an odd limit is offered as its own choice', () => {
        const presets = expiryPresets(10 * DAY, false);
        expect(presets[presets.length - 1]).toEqual({ label: '10 days (max)', seconds: 10 * DAY });
    });

    test('bypass ignores the limit', () => {
        expect(expiryPresets(DAY, true).some((p) => p.seconds === null)).toBe(true);
    });
});

describe('defaultExpiryPreset', () => {
    test('exact default, closest allowed one, or never', () => {
        const all = expiryPresets(0, false);
        expect(defaultExpiryPreset(all, 7 * DAY).seconds).toBe(7 * DAY);
        expect(defaultExpiryPreset(all, 0).seconds).toBeNull();
        const limited = expiryPresets(30 * DAY, false);
        expect(defaultExpiryPreset(limited, 0).seconds).toBe(30 * DAY);
        expect(defaultExpiryPreset(limited, 2 * DAY).seconds).toBe(DAY);
    });
});

describe('formatSeconds', () => {
    test('days, hours, minutes', () => {
        expect(formatSeconds(DAY)).toBe('1 day');
        expect(formatSeconds(3 * DAY)).toBe('3 days');
        expect(formatSeconds(5 * 3600)).toBe('5 hours');
        expect(formatSeconds(90)).toBe('2 minutes');
    });
});

describe('inviteUsesLabel', () => {
    test('limited and unlimited', () => {
        expect(inviteUsesLabel({ uses: 1, max_uses: 5 })).toBe('1 / 5');
        expect(inviteUsesLabel({ uses: 2, max_uses: null })).toBe('2 / unlimited');
    });
});

describe('inviteErrorState', () => {
    test('each state has its own message', () => {
        const titles = [
            'INVITE_EXPIRED',
            'INVITE_USED_UP',
            'INVITE_REVOKED',
            'INVITE_INVALID',
            'INVITES_DISABLED',
        ].map((code) => inviteErrorState(code, 410).title);
        expect(new Set(titles).size).toBe(5);
        expect(inviteErrorState(undefined, 429).title).toBe('Too many attempts');
        expect(inviteErrorState(undefined, 500).title).toBe('Something went wrong');
    });

    test('final errors end the form, a taken username does not', () => {
        expect(isFinalInviteError('INVITE_USED_UP')).toBe(true);
        expect(isFinalInviteError('USERNAME_TAKEN')).toBe(false);
        expect(isFinalInviteError(undefined)).toBe(false);
    });
});

describe('passwordProblems', () => {
    const policy: PasswordPolicy = {
        min_length: 12,
        max_length: 128,
        requires_upper: true,
        requires_lower: true,
        requires_digit: true,
    };

    test('lists the missing rules', () => {
        expect(passwordProblems('abc', policy)).toEqual([
            'At least 12 characters',
            'An uppercase letter',
            'A digit',
        ]);
        expect(passwordProblems('SecurePass123', policy)).toEqual([]);
        expect(passwordProblems('ÉCOLEÉCOLE12', policy)).toEqual(['A lowercase letter']);
    });
});

describe('usernameProblem', () => {
    test('same rules as the server', () => {
        expect(usernameProblem('ab', 3, 64)).not.toBeNull();
        expect(usernameProblem('Jean.Luc_9-x', 3, 64)).toBeNull();
        expect(usernameProblem('émilie', 3, 64)).toBeNull();
        expect(usernameProblem('a b', 3, 64)).not.toBeNull();
        expect(usernameProblem('a/b', 3, 64)).not.toBeNull();
        expect(usernameProblem('x'.repeat(65), 3, 64)).not.toBeNull();
    });
});
