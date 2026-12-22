<script setup lang="ts">
import type { TvChannel, TvEntry } from '~/types/tv';

// Banner of the TV screen, shown for a moment when the channel changes (or with I): the channel,
// what is on with how much of it is over, and what comes next.
const props = defineProps<{
    channel: TvChannel;
    entry: TvEntry | null;
    next: TvEntry | null;
    /** Time of the server, ms */
    now: number;
    viewers: number | null;
}>();

const progress = computed(() => (props.entry ? entryProgress(props.entry, props.now) * 100 : 0));
</script>

<template>
    <div
        class="flex max-w-xl items-center gap-3 rounded-xl bg-black/75 p-3 text-white shadow-xl
            backdrop-blur-sm sm:gap-4 sm:p-4"
        role="status"
    >
        <span class="font-mono text-2xl font-semibold tabular-nums sm:text-3xl">
            {{ channel.number }}
        </span>
        <TvChannelLogo :channel="channel" :size="44" class="hidden sm:flex" />
        <div class="min-w-0 flex-1">
            <p class="flex items-center gap-2 text-xs text-white/70">
                <span class="truncate font-medium">{{ channel.name }}</span>
                <span v-if="viewers" class="flex shrink-0 items-center gap-1">
                    <Icon name="heroicons:eye" size="12" />
                    {{ viewers }}
                </span>
            </p>
            <p class="truncate text-sm font-semibold sm:text-base">{{ entryTitle(entry) }}</p>
            <div v-if="entry" class="mt-1.5 flex items-center gap-2 text-[11px] text-white/60">
                <span class="tabular-nums">{{ formatAirTime(entry.starts_at) }}</span>
                <span class="h-0.5 flex-1 overflow-hidden rounded bg-white/20">
                    <span class="bg-lava block h-full" :style="{ width: `${progress}%` }" />
                </span>
                <span class="tabular-nums">{{ formatAirTime(entry.ends_at) }}</span>
            </div>
            <p v-if="next" class="mt-1 truncate text-[11px] text-white/60">
                Next, {{ formatAirTime(next.starts_at) }}: {{ entryTitle(next) }}
            </p>
        </div>
    </div>
</template>
