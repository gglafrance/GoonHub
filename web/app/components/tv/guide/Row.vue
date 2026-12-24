<script setup lang="ts">
import type { TvEntry, TvGuideChannel } from '~/types/tv';

// One channel of the TV guide: its name (kept visible on the left) and its programmes, those of
// the visible part only.
const props = defineProps<{
    channel: TvGuideChannel;
    from: number;
    to: number;
    pxPerMinute: number;
    /** Visible part, in pixels from the start of the range */
    view: { left: number; right: number };
    now: number;
    /** The channel being watched */
    current: boolean;
    selected: TvEntry | null;
    /** People watching, none to show: null or 0 */
    viewers: number | null;
}>();

const emit = defineEmits<{ tune: []; select: [entry: TvEntry] }>();

// Placed once per guide, then filtered while scrolling
const placed = computed(() =>
    props.channel.entries.flatMap((entry) => {
        const cell = guideCell(entry, props.from, props.to, props.pxPerMinute);
        return cell ? [{ entry, cell, ends: new Date(entry.ends_at).getTime() }] : [];
    }),
);
const cells = computed(() =>
    placed.value.filter(
        ({ cell }) => cell.left < props.view.right && cell.left + cell.width > props.view.left,
    ),
);
const airing = (entry: TvEntry, ends: number) =>
    ends > props.now && new Date(entry.starts_at).getTime() <= props.now;
</script>

<template>
    <div class="border-border flex h-14 border-b last:border-b-0">
        <button
            type="button"
            class="bg-surface border-border sticky left-0 z-20 flex w-[var(--tv-guide-col)] shrink-0
                items-center gap-2 border-r px-2 text-left"
            :title="`Watch ${channel.name}`"
            @click="emit('tune')"
        >
            <TvChannelLogo :channel="channel" :size="32" />
            <span class="hidden min-w-0 sm:block">
                <span class="text-dim flex items-center gap-2 font-mono text-[10px]">
                    {{ channel.number }}
                    <span
                        v-if="viewers"
                        class="flex items-center gap-0.5"
                        :title="`${viewers} watching`"
                    >
                        <Icon name="heroicons:eye" size="10" />
                        {{ viewers }}
                    </span>
                </span>
                <span
                    class="block truncate text-xs font-medium"
                    :class="current ? 'text-lava' : 'text-white'"
                >
                    {{ channel.name }}
                </span>
            </span>
        </button>
        <div class="relative flex-1 overflow-hidden">
            <button
                v-for="{ entry, cell, ends } in cells"
                :key="entry.starts_at"
                type="button"
                class="absolute inset-y-1 overflow-hidden rounded-md border text-left
                    transition-colors"
                :class="[
                    selected && sameShowing(selected, entry)
                        ? 'border-lava'
                        : 'border-border hover:border-border-hover',
                    airing(entry, ends)
                        ? 'bg-lava/15'
                        : ends <= now
                          ? 'bg-white/[0.02] opacity-60'
                          : 'bg-white/5',
                ]"
                :style="{ left: `${cell.left}px`, width: `${Math.max(2, cell.width - 2)}px` }"
                :title="`${entryTitle(entry)}, ${entryTimes(entry)}`"
                @click="emit('select', entry)"
            >
                <span v-if="cell.width > 36" class="block px-1.5">
                    <span class="block truncate text-[11px] font-medium text-white">
                        {{ entryTitle(entry) }}
                    </span>
                    <span class="text-dim block truncate text-[10px] tabular-nums">
                        {{ formatAirTime(entry.starts_at) }}
                    </span>
                </span>
            </button>
        </div>
    </div>
</template>
