<script setup lang="ts">
import type { SwipeSession } from '~/types/swipe';

// Who is in the session and how far they are: a number of cards, never what they answered.
defineProps<{ session: SwipeSession; removable?: boolean }>();
defineEmits<{ remove: [userId: number] }>();
</script>

<template>
    <ul class="space-y-2">
        <li v-for="p in session.participants" :key="p.id" class="flex items-center gap-2.5">
            <SocialUserAvatar
                :username="p.username"
                :display-name="p.display_name"
                :user-id="p.id"
                :avatar-version="p.avatar_version"
                size="xs"
            />
            <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2 text-xs">
                    <span class="truncate text-white">{{ swipeUserName(p) }}</span>
                    <span v-if="p.is_creator" class="text-dim text-[10px]">host</span>
                    <span class="text-dim ml-auto shrink-0 font-mono text-[10px]">
                        <template v-if="p.status === 'joined'">
                            {{ p.voted }} / {{ session.cards }}
                        </template>
                        <template v-else>Invited</template>
                    </span>
                </div>
                <div class="bg-surface mt-1 h-0.5 overflow-hidden rounded-full">
                    <div
                        class="bg-lava/70 h-full transition-all"
                        :style="{
                            width: `${session.cards ? (p.voted / session.cards) * 100 : 0}%`,
                        }"
                    />
                </div>
            </div>
            <button
                v-if="removable && !p.is_creator"
                type="button"
                class="text-dim hover:text-lava shrink-0"
                :title="`Remove ${swipeUserName(p)}`"
                :aria-label="`Remove ${swipeUserName(p)}`"
                @click="$emit('remove', p.id)"
            >
                <Icon name="heroicons:x-mark" size="14" />
            </button>
        </li>
    </ul>
</template>
