<script setup lang="ts">
import type { UserSession } from '~/types/sessions';

// One signed-in device: kind, label, badges, client and times, and its sign out button.
defineProps<{
    session: UserSession;
    // Admin lists: show whose session it is
    showUser?: boolean;
    canRevoke: boolean;
    revoking: boolean;
}>();

defineEmits<{
    revoke: [];
}>();
</script>

<template>
    <li class="flex items-start gap-3 py-3">
        <div
            class="border-border bg-void/60 flex h-9 w-9 shrink-0 items-center justify-center
                rounded-lg border"
            :class="session.current ? 'border-emerald/30 text-emerald' : 'text-dim'"
        >
            <Icon :name="sessionDeviceIcon(session.device_type)" size="18" />
        </div>

        <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
                <span v-if="showUser && session.username" class="text-xs font-semibold text-white">
                    {{ session.username }}
                </span>
                <span class="truncate text-xs text-white/90" :title="session.user_agent">
                    {{ session.device }}
                </span>
                <span
                    v-if="session.current"
                    class="border-emerald/30 bg-emerald/10 text-emerald rounded-full border px-2
                        py-0.5 text-[10px] font-medium"
                >
                    This device
                </span>
                <span
                    v-if="session.legacy"
                    class="border-border text-dim rounded-full border px-2 py-0.5 text-[10px]"
                    title="Signed in before session tracking: the device was first seen after the update"
                >
                    Before tracking
                </span>
            </div>
            <div class="text-dim mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-[11px]">
                <span v-if="session.ip" class="font-mono">{{ session.ip }}</span>
                <span v-if="session.country">{{ session.country }}</span>
                <span>
                    Signed in
                    <UiFormattedDate :datetime="session.created_at" time />
                </span>
                <span>
                    Active
                    <span v-if="session.current">now</span>
                    <NuxtTime v-else :datetime="session.last_seen_at" relative />
                </span>
            </div>
        </div>

        <button
            v-if="canRevoke && !session.current"
            :disabled="revoking"
            class="text-lava/70 hover:text-lava hover:border-lava/40 border-border shrink-0
                rounded-lg border px-2.5 py-1 text-[11px] transition-colors
                disabled:cursor-not-allowed disabled:opacity-40"
            @click="$emit('revoke')"
        >
            Sign out
        </button>
    </li>
</template>
