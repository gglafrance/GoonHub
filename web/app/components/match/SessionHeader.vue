<script setup lang="ts">
import type { SwipeSession } from '~/types/swipe';

// Top of a session: name, who with, time left, and the button of its settings.
const props = defineProps<{ session: SwipeSession }>();
defineEmits<{ manage: [] }>();

const userId = computed(() => useAuthStore().user?.id ?? 0);
const people = computed(() =>
    swipePeopleLabel(
        props.session.participants.filter((p) => p.id !== userId.value).map(swipeUserName),
    ),
);
const status = computed(() =>
    props.session.running
        ? swipeTimeLeft(props.session.expires_at)
        : swipeEndLabel(props.session.end_reason),
);
</script>

<template>
    <header class="flex items-center gap-3">
        <NuxtLink to="/match" class="text-dim hover:text-white" aria-label="All sessions">
            <Icon name="heroicons:arrow-left" size="18" />
        </NuxtLink>
        <div class="min-w-0 flex-1">
            <h1 class="truncate text-sm font-semibold text-white">{{ session.name }}</h1>
            <p class="text-dim truncate text-[11px]">With {{ people }} - {{ status }}</p>
        </div>
        <button
            v-if="session.joined"
            type="button"
            class="border-border text-dim flex h-9 w-9 items-center justify-center rounded-lg border
                transition-colors hover:text-white"
            title="People and settings"
            aria-label="People and settings"
            @click="$emit('manage')"
        >
            <Icon name="heroicons:cog-6-tooth" size="16" />
        </button>
    </header>
</template>
