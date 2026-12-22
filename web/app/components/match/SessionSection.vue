<script setup lang="ts">
import type { SwipeSession } from '~/types/swipe';

// A titled group of sessions; nothing when it is empty.
defineProps<{ title: string; sessions: SwipeSession[]; busy: string }>();
defineEmits<{ join: [session: SwipeSession]; decline: [session: SwipeSession] }>();
</script>

<template>
    <section v-if="sessions.length" class="mb-8">
        <h2 class="text-dim mb-3 text-[11px] font-semibold tracking-wider uppercase">
            {{ title }}
        </h2>
        <div class="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
            <MatchSessionCard
                v-for="s in sessions"
                :key="s.id"
                :session="s"
                :busy="busy === s.id"
                @join="$emit('join', s)"
                @decline="$emit('decline', s)"
            />
        </div>
    </section>
</template>
