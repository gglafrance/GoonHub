<script setup lang="ts">
import type { PlaylistUserInfo } from '~/types/playlist';

// Overlapping avatars of the collaborators of a playlist (at most `max`, then "+N").
const props = withDefaults(
    defineProps<{
        users: PlaylistUserInfo[];
        max?: number;
        size?: 'xs' | 'sm';
    }>(),
    { max: 4, size: 'xs' },
);

const stack = computed(() => collaboratorStack(props.users, props.max));
const names = computed(() => props.users.map((u) => u.display_name || u.username).join(', '));
</script>

<template>
    <span class="flex items-center" :title="names">
        <SocialUserAvatar
            v-for="(u, i) in stack.shown"
            :key="u.id"
            :username="u.username"
            :display-name="u.display_name"
            :user-id="u.id"
            :avatar-version="u.avatar_version"
            :size="size"
            class="ring-void ring-2"
            :class="i > 0 ? '-ml-1.5' : ''"
        />
        <span
            v-if="stack.more > 0"
            class="border-border bg-panel ring-void -ml-1.5 flex items-center justify-center
                rounded-full border font-mono text-[9px] text-white ring-2"
            :class="size === 'xs' ? 'h-6 w-6' : 'h-8 w-8'"
        >
            +{{ stack.more }}
        </span>
    </span>
</template>
