<script setup lang="ts">
import type { PlaylistUserInfo } from '~/types/playlist';

// "Added by" of an item of a collaborative playlist: a small avatar, the name on hover (and
// next to it from sm up when `label`).
defineProps<{ user: PlaylistUserInfo; label?: boolean }>();
</script>

<template>
    <span
        class="text-dim inline-flex min-w-0 items-center gap-1 text-[10px]"
        :title="`Added by ${user.display_name || user.username}`"
    >
        <SocialUserAvatar
            :username="user.username"
            :display-name="user.display_name"
            :user-id="user.id"
            :avatar-version="user.avatar_version"
            size="xs"
            class="h-4! w-4! text-[7px]!"
        />
        <span v-if="label" class="hidden truncate sm:inline">{{
            user.display_name || user.username
        }}</span>
    </span>
</template>
