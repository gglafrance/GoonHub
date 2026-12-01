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
    <div class="border-border bg-void/40 rounded-lg border px-3 py-2.5 text-xs">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1.5">
            <span class="font-mono text-white">{{ invite.code_prefix }}…</span>
            <span
                class="rounded-full border px-2 py-0.5 text-[10px] font-medium"
                :class="inviteStatusClass(invite.status)"
            >
                {{ INVITE_STATUS_LABELS[invite.status] }}
            </span>
            <span class="text-muted" title="Uses">
                <Icon name="heroicons:user-group" size="12" class="mr-0.5 inline opacity-60" />
                {{ inviteUsesLabel(invite) }}
            </span>
            <span class="text-dim">
                <Icon name="heroicons:clock" size="12" class="mr-0.5 inline opacity-60" />
                <template v-if="invite.expires_at">
                    <template v-if="invite.status === 'expired'">expired</template>
                    <template v-else>expires</template>
                    <NuxtTime :datetime="invite.expires_at" relative />
                </template>
                <template v-else>never expires</template>
            </span>
            <span v-if="invite.role" class="text-dim">
                role <span class="text-muted">{{ invite.role }}</span>
            </span>
            <span v-else class="text-lava/80">role deleted</span>

            <div class="ml-auto flex items-center gap-2">
                <button
                    v-if="invite.accounts.length > 0"
                    class="text-dim text-[11px] transition-colors hover:text-white"
                    @click="expanded = !expanded"
                >
                    {{ invite.accounts.length }}
                    {{ invite.accounts.length === 1 ? 'account' : 'accounts' }}
                    <Icon
                        :name="expanded ? 'heroicons:chevron-up' : 'heroicons:chevron-down'"
                        size="11"
                        class="inline"
                    />
                </button>
                <button
                    v-if="invite.status === 'active'"
                    class="text-dim text-[11px] transition-colors hover:text-white
                        disabled:opacity-40"
                    :disabled="busy"
                    @click="$emit('revoke')"
                >
                    Revoke
                </button>
                <button
                    class="text-lava/70 hover:text-lava text-[11px] transition-colors
                        disabled:opacity-40"
                    :disabled="busy"
                    @click="$emit('delete')"
                >
                    Delete
                </button>
            </div>
        </div>

        <div class="text-dim mt-1.5 flex flex-wrap gap-x-3 gap-y-1 text-[11px]">
            <span v-if="showCreator"
                >by <span class="text-muted">{{ invite.created_by.username }}</span></span
            >
            <span>created <UiFormattedDate :datetime="invite.created_at" time /></span>
            <span v-if="invite.username">
                username <span class="text-muted">{{ invite.username }}</span>
            </span>
            <span v-if="invite.auto_friend">
                <Icon name="heroicons:user-plus" size="11" class="inline" /> becomes a friend
            </span>
            <span
                v-if="invite.permissions.length > 0"
                :title="invite.permissions.map((p) => `${p.effect} ${p.permission}`).join('\n')"
            >
                {{ invite.permissions.length }} permission
                {{ invite.permissions.length === 1 ? 'override' : 'overrides' }}
            </span>
            <span v-if="invite.revoked_at">
                revoked
                <template v-if="invite.revoked_by">by {{ invite.revoked_by.username }}</template>
                <NuxtTime :datetime="invite.revoked_at" relative />
            </span>
        </div>
        <p v-if="invite.note" class="text-muted mt-1.5 text-[11px] break-words italic">
            {{ invite.note }}
        </p>

        <ul v-if="expanded" class="border-border mt-2 space-y-1 border-t pt-2">
            <li
                v-for="account in invite.accounts"
                :key="account.user_id"
                class="flex items-center justify-between text-[11px]"
            >
                <NuxtLink
                    :to="`/u/${encodeURIComponent(account.username)}`"
                    class="hover:text-lava text-white"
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
