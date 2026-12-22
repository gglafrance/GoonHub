<script setup lang="ts">
import type { SwipeSession } from '~/types/swipe';

// Shown instead of the cards to someone invited who has not answered yet.
defineProps<{ session: SwipeSession; busy: boolean; error: string }>();
defineEmits<{ join: []; decline: [] }>();
</script>

<template>
    <div class="flex flex-1 items-center justify-center">
        <div class="glass-panel w-full max-w-sm p-6 text-center">
            <SocialUserAvatar
                :username="session.creator.username"
                :display-name="session.creator.display_name"
                :user-id="session.creator.id"
                :avatar-version="session.creator.avatar_version"
                size="lg"
                class="mx-auto"
            />
            <p class="mt-3 text-sm font-semibold text-white">
                {{ swipeUserName(session.creator) }} invites you to swipe
            </p>
            <p class="text-dim mt-1 text-xs">
                {{ session.cards }} videos, {{ session.participants.length }} people. Only the ones
                you agree on are shown: nobody sees what you refuse.
            </p>
            <template v-if="session.running">
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow mt-5 w-full rounded-lg py-2.5 text-xs
                        font-semibold text-white transition-colors disabled:opacity-50"
                    :disabled="busy"
                    @click="$emit('join')"
                >
                    Join and swipe
                </button>
                <button
                    type="button"
                    class="text-dim mt-2 px-3 py-2 text-xs transition-colors hover:text-white"
                    :disabled="busy"
                    @click="$emit('decline')"
                >
                    Decline
                </button>
            </template>
            <p v-else class="text-dim mt-4 text-xs">This session is over.</p>
            <p v-if="error" class="text-lava mt-2 text-[11px]" role="alert">{{ error }}</p>
        </div>
    </div>
</template>
