// Invitation links to create accounts (contract: docs/INVITES.md).

export type InviteStatus = 'active' | 'revoked' | 'expired' | 'used_up' | 'invalid';

export interface InvitePermission {
    permission: string;
    effect: 'allow' | 'deny';
}

export interface InviteUserRef {
    id: number;
    username: string;
}

export interface InviteAccount {
    user_id: number;
    username: string;
    created_at: string;
}

/** An invite as listed by GET /invites (never its code). */
export interface Invite {
    id: number;
    code_prefix: string;
    created_by: InviteUserRef;
    role: string | null;
    permissions: InvitePermission[];
    max_uses: number | null;
    uses: number;
    expires_at: string | null;
    note: string | null;
    username: string | null;
    auto_friend: boolean;
    revoked_at: string | null;
    revoked_by: InviteUserRef | null;
    created_at: string;
    status: InviteStatus;
    accounts: InviteAccount[];
}

export interface InvitesResponse {
    invites: Invite[];
    total: number;
    page: number;
    limit: number;
}

/** POST /invites: the code is only given now. */
export interface CreatedInvite {
    invite: Invite;
    code: string;
}

export interface CreateInviteBody {
    role: string;
    permissions: InvitePermission[];
    max_uses: number | null;
    expires_in: number | null;
    note: string;
    username: string;
    auto_friend: boolean;
}

export interface InviteRoleOption {
    name: string;
    description: string;
}

export interface InvitePermissionOption {
    name: string;
    group: string;
    description: string;
    can_allow: boolean;
}

/** GET /invites/options: what the signed-in user may do with invites. */
export interface InviteOptions {
    enabled: boolean;
    can_create: boolean;
    can_manage_all: boolean;
    can_grant_roles: boolean;
    can_grant_permissions: boolean;
    bypass_limits: boolean;
    can_auto_friend: boolean;
    default_role: string;
    roles: InviteRoleOption[];
    permissions: InvitePermissionOption[];
    default_expiry_seconds: number;
    max_expiry_seconds: number;
    max_uses: number;
    max_active_per_user: number;
    active_count: number;
}

export interface PasswordPolicy {
    min_length: number;
    max_length: number;
    requires_upper: boolean;
    requires_lower: boolean;
    requires_digit: boolean;
}

/** GET /invite-links/:code (public). */
export interface InvitePreview {
    inviter: { username: string; display_name: string };
    username: string | null;
    expires_at: string | null;
    auto_friend: boolean;
    password_policy: PasswordPolicy;
    username_min_length: number;
    username_max_length: number;
}
