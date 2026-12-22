<script setup lang="ts">
import type { AdminUser } from '~/types/admin';
import type { RoleSummary } from '~/types/permissions';

defineProps<{
    user: AdminUser;
    // The user's role when known (badge style)
    role: RoleSummary | null;
    shareSaving: boolean;
}>();

defineEmits<{
    shareMarkers: [share: boolean];
    editRole: [];
    permissions: [];
    resetPassword: [];
    sessions: [];
    delete: [];
}>();

const perms = useMyPermissions();

const { formatDateTime } = useDateFormatter();

const formatDate = (dateStr: string | null): string =>
    dateStr ? formatDateTime(dateStr) : 'Never';
</script>

<template>
    <tr
        class="border-border border-b last:border-0 max-lg:flex max-lg:flex-wrap max-lg:items-center
            max-lg:gap-x-3 max-lg:gap-y-2 max-lg:px-4 max-lg:py-3.5"
    >
        <td class="py-3 pr-4 pl-5 text-sm text-white max-lg:p-0">
            {{ user.username }}
            <div
                v-if="user.invited_by"
                class="text-dim text-[13px]"
                :title="
                    user.invited_by.invite_id
                        ? `Invite #${user.invited_by.invite_id}`
                        : 'Invite deleted'
                "
            >
                invited by {{ user.invited_by.inviter_username || 'a deleted user' }}
            </div>
        </td>
        <td class="py-3 pr-4 max-lg:p-0">
            <span
                class="inline-block rounded-md border px-1.5 py-px text-xs font-medium"
                :class="roleBadgeClass(role ?? user.role)"
            >
                {{ user.role }}
            </span>
        </td>
        <td
            class="py-3 pr-4 max-lg:ml-auto max-lg:flex max-lg:items-center max-lg:gap-2 max-lg:p-0"
        >
            <span class="text-dim lg:hidden">Shares markers</span>
            <UiToggle
                :model-value="user.share_markers"
                :disabled="shareSaving"
                :title="
                    user.share_markers
                        ? `Every user sees ${user.username}'s markers`
                        : `Only ${user.username} sees their markers`
                "
                @update:model-value="$emit('shareMarkers', $event)"
            />
        </td>
        <td class="text-dim py-3 pr-4 whitespace-nowrap tabular-nums max-lg:hidden">
            {{ formatDate(user.created_at) }}
        </td>
        <td class="text-dim py-3 pr-4 whitespace-nowrap tabular-nums max-lg:w-full max-lg:p-0">
            <span class="lg:hidden">Last sign-in:</span> {{ formatDate(user.last_login_at) }}
        </td>
        <td class="py-2 pr-4 max-lg:w-full max-lg:p-0">
            <div class="flex flex-wrap gap-1.5 lg:flex-nowrap lg:justify-end">
                <button type="button" class="settings-button h-8 px-2.5" @click="$emit('editRole')">
                    Role
                </button>
                <button
                    type="button"
                    class="settings-button h-8 px-2.5"
                    title="What this user can do, whatever their role"
                    @click="$emit('permissions')"
                >
                    Permissions
                </button>
                <button
                    type="button"
                    class="settings-button h-8 px-2.5"
                    @click="$emit('resetPassword')"
                >
                    Password
                </button>
                <button
                    v-if="perms.has('sessions:view_all')"
                    type="button"
                    class="settings-button h-8 px-2.5"
                    title="Signed-in devices"
                    @click="$emit('sessions')"
                >
                    Sessions
                </button>
                <button
                    type="button"
                    class="settings-button-danger h-8 px-2.5"
                    @click="$emit('delete')"
                >
                    Delete
                </button>
            </div>
        </td>
    </tr>
</template>
