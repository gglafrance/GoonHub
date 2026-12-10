// Invitation links (docs/INVITES.md): pure helpers of the invite page and the Invites panel.
// Tests in web/tests/invites.test.ts.
import type { Invite, InviteStatus, PasswordPolicy } from '~/types/invites';

/** Live event: an account was created through an invite (managers, and the inviter). */
export const INVITE_SSE_EVENT = 'invite:redeemed';

/** The public page of an invite code, on this server. */
export function inviteLink(origin: string, code: string): string {
    return `${origin.replace(/\/+$/, '')}/invite/${encodeURIComponent(code)}`;
}

export interface ExpiryPreset {
    label: string;
    // seconds; null = never
    seconds: number | null;
}

const HOUR = 3600;
const DAY = 24 * HOUR;

const EXPIRY_PRESETS: ExpiryPreset[] = [
    { label: '1 hour', seconds: HOUR },
    { label: '1 day', seconds: DAY },
    { label: '7 days', seconds: 7 * DAY },
    { label: '30 days', seconds: 30 * DAY },
    { label: '90 days', seconds: 90 * DAY },
    { label: '1 year', seconds: 365 * DAY },
    { label: 'Never', seconds: null },
];

/**
 * Expiry choices allowed by the limits: maxSeconds 0 = no limit; without a limit (or with
 * bypass) every preset, else those within the limit and the limit itself.
 */
export function expiryPresets(maxSeconds: number, bypass: boolean): ExpiryPreset[] {
    if (bypass || maxSeconds <= 0) return EXPIRY_PRESETS;
    const out = EXPIRY_PRESETS.filter((p) => p.seconds !== null && p.seconds <= maxSeconds);
    if (!out.some((p) => p.seconds === maxSeconds)) {
        out.push({ label: `${formatSeconds(maxSeconds)} (max)`, seconds: maxSeconds });
    }
    return out;
}

/** The preset closest to the default expiry (0 = never) among the allowed ones. */
export function defaultExpiryPreset(presets: ExpiryPreset[], defaultSeconds: number): ExpiryPreset {
    const want = defaultSeconds > 0 ? defaultSeconds : null;
    const exact = presets.find((p) => p.seconds === want);
    if (exact) return exact;
    const finite = presets.filter((p) => p.seconds !== null);
    if (want === null || finite.length === 0) return presets[presets.length - 1]!;
    return finite.reduce((best, p) =>
        Math.abs((p.seconds ?? 0) - want) < Math.abs((best.seconds ?? 0) - want) ? p : best,
    );
}

/** "3 days", "5 hours", "45 minutes". */
export function formatSeconds(seconds: number): string {
    const plural = (n: number, unit: string) => `${n} ${unit}${n === 1 ? '' : 's'}`;
    if (seconds >= DAY && seconds % DAY === 0) return plural(seconds / DAY, 'day');
    if (seconds >= HOUR && seconds % HOUR === 0) return plural(seconds / HOUR, 'hour');
    return plural(Math.max(1, Math.round(seconds / 60)), 'minute');
}

/** "1 / 5", "2 / unlimited". */
export function inviteUsesLabel(invite: Pick<Invite, 'uses' | 'max_uses'>): string {
    return `${invite.uses} / ${invite.max_uses ?? 'unlimited'}`;
}

export const INVITE_STATUS_LABELS: Record<InviteStatus, string> = {
    active: 'Active',
    revoked: 'Revoked',
    expired: 'Expired',
    used_up: 'Used up',
    invalid: 'Invalid',
};

/** Badge classes of a status (active stands out, the others are muted). */
export function inviteStatusClass(status: InviteStatus): string {
    switch (status) {
        case 'active':
            return 'border-emerald/30 bg-emerald/10 text-emerald';
        case 'revoked':
        case 'invalid':
            return 'border-lava/30 bg-lava/10 text-lava';
        default:
            return 'border-white/10 bg-white/5 text-dim';
    }
}

/** What the invite page says for an error code of the public invite API. */
export interface InviteErrorState {
    title: string;
    message: string;
}

export function inviteErrorState(code: string | undefined, status: number): InviteErrorState {
    switch (code) {
        case 'INVITE_EXPIRED':
            return {
                title: 'This invite has expired',
                message: 'Ask the person who invited you for a new link.',
            };
        case 'INVITE_USED_UP':
            return {
                title: 'This invite has already been used',
                message: 'Every account this link allowed has been created. Ask for a new link.',
            };
        case 'INVITE_REVOKED':
            return {
                title: 'This invite was revoked',
                message: 'The link no longer works. Ask the person who invited you for a new one.',
            };
        case 'INVITES_DISABLED':
            return {
                title: 'Invitations are disabled',
                message: 'This server does not accept new accounts through invites right now.',
            };
        case 'INVITE_INVALID':
            return {
                title: 'This invite link is not valid',
                message:
                    'Check that you copied the whole link, or ask the person who invited you for a new one.',
            };
    }
    if (status === 429) {
        return {
            title: 'Too many attempts',
            message: 'Wait a minute, then reload the page.',
        };
    }
    return {
        title: 'Something went wrong',
        message: 'The invite could not be loaded. Reload the page to try again.',
    };
}

/** Error codes after which the sign-up form cannot be retried (the invite itself is the problem). */
export function isFinalInviteError(code: string | undefined): boolean {
    return (
        code === 'INVITE_EXPIRED' ||
        code === 'INVITE_USED_UP' ||
        code === 'INVITE_REVOKED' ||
        code === 'INVITE_INVALID' ||
        code === 'INVITES_DISABLED'
    );
}

/** The password rules not met yet (empty: the password follows the policy). */
export function passwordProblems(password: string, policy: PasswordPolicy): string[] {
    const out: string[] = [];
    if (password.length < policy.min_length) out.push(`At least ${policy.min_length} characters`);
    if (password.length > policy.max_length) out.push(`At most ${policy.max_length} characters`);
    if (policy.requires_upper && !/\p{Lu}/u.test(password)) out.push('An uppercase letter');
    if (policy.requires_lower && !/\p{Ll}/u.test(password)) out.push('A lowercase letter');
    if (policy.requires_digit && !/\p{Nd}/u.test(password)) out.push('A digit');
    return out;
}

/** The username problem, or null (same rules as the server: letters, digits, . - _). */
export function usernameProblem(username: string, min: number, max: number): string | null {
    const n = [...username].length;
    if (n < min || n > max) return `${min} to ${max} characters`;
    if (!/^[\p{L}\p{Nd}._-]+$/u.test(username))
        return 'Letters, digits, dots, dashes and underscores only';
    return null;
}
