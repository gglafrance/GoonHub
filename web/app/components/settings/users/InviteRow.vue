<script setup lang="ts">
import type { Invite } from '~/types/invites';

// One invite of the Invites panel: state, uses, expiry, what it gives, the accounts created.
defineProps<{
    invite: Invite;
    // everyone's invites: show who created each
    showCreator: boolean;
    busy: boolean;
}>();

defineEmits<{
    revoke: [];
    delete: [];
}>();

const expanded = ref(false);
</script>

<template>
    <div class="px-4 py-3.5 text-[13px] sm:px-5">
        <div class="flex flex-wrap items-start gap-x-6 gap-y-3">
            <div class="min-w-0 flex-1 basis-64">
                <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                    <span class="font-mono text-sm text-white">{{ invite.code_prefix }}…</span>
                    <span
                        class="rounded-md border px-1.5 py-px text-xs font-medium"
                        :class="inviteStatusClass(invite.status)"
                    >
                        {{ INVITE_STATUS_LABELS[invite.status] }}
                    </span>
                    <span v-if="invite.note" class="break-words text-white/85">{{
                        invite.note
                    }}</span>
                </div>
                <div class="text-dim mt-1 flex flex-wrap gap-x-4 gap-y-0.5">
                    <span>Used {{ inviteUsesLabel(invite) }}</span>
                    <span v-if="invite.expires_at">
                        {{ invite.status === 'expired' ? 'Expired' : 'Expires' }}
                        <NuxtTime :datetime="invite.expires_at" relative />
                    </span>
                    <span v-else>Never expires</span>
                    <span v-if="invite.role">Role {{ invite.role }}</span>
                    <span v-else class="text-lava">Role deleted</span>
                    <span v-if="invite.username">Username {{ invite.username }}</span>
                    <span v-if="invite.auto_friend">Becomes a friend</span>
                    <span
                        v-if="invite.permissions.length > 0"
                        :title="
                            invite.permissions.map((p) => `${p.effect} ${p.permission}`).join('\n')
                        "
                    >
                        {{ invite.permissions.length }}
                        {{ invite.permissions.length === 1 ? 'permission' : 'permissions' }} changed
                    </span>
                    <span>
                        Created
                        <template v-if="showCreator"
                            >by {{ invite.created_by.username }}{{ ' ' }}</template
                        >
                        <UiFormattedDate :datetime="invite.created_at" time />
                    </span>
                    <span v-if="invite.revoked_at">
                        Revoked
                        <template v-if="invite.revoked_by"
                            >by {{ invite.revoked_by.username }}{{ ' ' }}</template
                        >
                        <NuxtTime :datetime="invite.revoked_at" relative />
                    </span>
                </div>
            </div>

            <div class="flex items-center gap-1.5">
                <button
                    v-if="invite.accounts.length > 0"
                    type="button"
                    class="settings-button h-8 px-2.5"
                    :aria-expanded="expanded"
                    @click="expanded = !expanded"
                >
                    {{ invite.accounts.length }}
                    {{ invite.accounts.length === 1 ? 'account' : 'accounts' }}
                    <Icon
                        name="heroicons:chevron-down"
                        size="14"
                        class="transition-transform"
                        :class="{ 'rotate-180': expanded }"
                    />
                </button>
                <button
                    v-if="invite.status === 'active'"
                    type="button"
                    class="settings-button h-8 px-2.5"
                    :disabled="busy"
                    @click="$emit('revoke')"
                >
                    Revoke
                </button>
                <button
                    type="button"
                    class="settings-button-danger h-8 px-2.5"
                    :disabled="busy"
                    @click="$emit('delete')"
                >
                    Delete
                </button>
            </div>
        </div>

        <ul v-if="expanded" class="border-border mt-3 space-y-1.5 border-t pt-3">
            <li
                v-for="account in invite.accounts"
                :key="account.user_id"
                class="flex items-center justify-between gap-3"
            >
                <NuxtLink
                    :to="`/u/${encodeURIComponent(account.username)}`"
                    class="text-white underline-offset-2 hover:underline"
                >
                    {{ account.username }}
                </NuxtLink>
                <span class="text-dim"
                    ><UiFormattedDate :datetime="account.created_at" time
                /></span>
            </li>
        </ul>
    </div>
</template>
