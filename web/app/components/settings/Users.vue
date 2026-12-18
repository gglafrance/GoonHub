<script setup lang="ts">
// Settings > Users: users (users:manage), roles with their permissions (roles:manage),
// invites (invites:create, invites:manage_all; docs/INVITES.md) and the active sessions
// (sessions:view_all, sessions:revoke_everyone; docs/SESSIONS.md).
const props = defineProps<{ section: string }>();
const perms = useMyPermissions();
const { roles, catalog, loading, error: loadError, load, refreshRoles } = useRbacAdmin();
const { message, error, setMessage, setError } = useSettingsMessage();

const canManageUsers = computed(() => perms.has('users:manage'));
const canManageRoles = computed(() => perms.has('roles:manage'));
// Active sessions of every user (docs/SESSIONS.md); the tab also opens with these alone
const canSeeSessions = computed(() =>
    perms.hasAny('sessions:view_all', 'sessions:revoke_everyone'),
);
const canSeeRoles = computed(() => canManageUsers.value || canManageRoles.value);
const canInvite = computed(() => perms.hasAny('invites:create', 'invites:manage_all'));

onMounted(() => {
    // the roles API needs users:manage or roles:manage (an inviter only gets the invites)
    if (canSeeRoles.value && ['members', 'roles'].includes(props.section)) load();
});

// A change of roles, role permissions or overrides may change the signed-in user's own
// permissions: refresh them too
const onRolesChanged = () => {
    void refreshRoles();
    void perms.load(true);
};
</script>

<template>
    <div class="space-y-6">
        <div
            v-if="message"
            class="border-emerald/20 bg-emerald/5 text-emerald rounded-lg border px-3 py-2 text-xs"
        >
            {{ message }}
        </div>
        <div
            v-if="error || loadError"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error || loadError }}
        </div>

        <SettingsUsersUserTable
            v-if="canManageUsers && section === 'members'"
            :roles="roles"
            :catalog="catalog"
            @message="setMessage"
            @error="setError"
            @roles-changed="onRolesChanged"
        />

        <SettingsUsersInvitesPanel
            v-if="canInvite && section === 'invites'"
            @message="setMessage"
            @error="setError"
        />

        <SettingsUsersRolesPanel
            v-if="canSeeRoles && section === 'roles'"
            :roles="roles"
            :catalog="catalog"
            :loading="loading"
            :editable="canManageRoles"
            @message="setMessage"
            @roles-changed="onRolesChanged"
        />

        <SettingsUsersSessionsPanel
            v-if="canSeeSessions && section === 'sessions'"
            @message="setMessage"
            @error="setError"
        />
    </div>
</template>
