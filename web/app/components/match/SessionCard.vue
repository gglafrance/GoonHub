<script setup lang="ts">
import type { SwipeSession } from '~/types/swipe';

// A session in the list of /match.
const props = defineProps<{ session: SwipeSession; busy?: boolean }>();
defineEmits<{ join: []; decline: [] }>();

const userId = computed(() => useAuthStore().user?.id ?? 0);
const others = computed(() => props.session.participants.filter((p) => p.id !== userId.value));
const people = computed(() => swipePeopleLabel(others.value.map(swipeUserName)));
const invited = computed(() => props.session.running && !props.session.joined);
const status = computed(() => {
    const s = props.session;
    if (!s.running) return swipeEndLabel(s.end_reason);
    return swipeTimeLeft(s.expires_at);
});
const NuxtLinkComponent = resolveComponent('NuxtLink');
</script>

<template>
    <component
        :is="invited ? 'div' : NuxtLinkComponent"
        :to="invited ? undefined : swipePath(session.id)"
        class="border-border bg-panel block rounded-xl border p-4 transition-colors"
        :class="invited ? 'border-lava/40' : 'hover:border-lava/30'"
    >
        <div class="flex items-center gap-3">
            <div class="flex -space-x-2">
                <SocialUserAvatar
                    v-for="p in others.slice(0, 3)"
                    :key="p.id"
                    :username="p.username"
                    :display-name="p.display_name"
                    :user-id="p.id"
                    :avatar-version="p.avatar_version"
                    size="sm"
                    class="ring-panel ring-2"
                />
            </div>
            <div class="min-w-0 flex-1">
                <div class="truncate text-sm font-semibold text-white">{{ session.name }}</div>
                <div class="text-dim truncate text-[11px]">
                    <template v-if="invited">
                        {{ swipeUserName(session.creator) }} invites you
                    </template>
                    <template v-else>With {{ people }}</template>
                </div>
            </div>
            <span
                v-if="session.joined && session.matches"
                class="bg-lava/15 text-lava flex shrink-0 items-center gap-1 rounded-full px-2
                    py-0.5 text-[11px] font-semibold"
                :title="`${session.matches} matches`"
            >
                <Icon name="heroicons:heart-solid" size="11" />
                {{ session.matches }}
            </span>
        </div>
        <div v-if="session.joined" class="bg-surface mt-3 h-1 overflow-hidden rounded-full">
            <div
                class="bg-lava h-full"
                :style="{ width: `${session.cards ? (session.voted / session.cards) * 100 : 0}%` }"
            />
        </div>
        <div class="text-dim mt-2 flex items-center gap-3 text-[11px]">
            <span v-if="session.joined">{{ session.voted }} / {{ session.cards }} cards</span>
            <span v-else>{{ session.cards }} cards</span>
            <span class="ml-auto">{{ status }}</span>
        </div>
        <div v-if="invited" class="mt-3 flex gap-2">
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow flex-1 rounded-lg py-2 text-xs font-semibold
                    text-white transition-colors disabled:opacity-50"
                :disabled="busy"
                @click="$emit('join')"
            >
                Join
            </button>
            <button
                type="button"
                class="border-border text-dim rounded-lg border px-4 py-2 text-xs transition-colors
                    hover:text-white disabled:opacity-50"
                :disabled="busy"
                @click="$emit('decline')"
            >
                Decline
            </button>
        </div>
    </component>
</template>
