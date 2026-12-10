<script setup lang="ts">
import type { WatchHistoryEntry } from '~/types/watch';

const props = defineProps<{
    dateKey: string;
    dateLabel: string;
    entries: WatchHistoryEntry[];
    entryCount: number;
    // the user's ratings / likes / jizz counts, by scene id (card badges)
    cardData?: HistoryCardData;
    // how many of the cards to render for now (the page renders the list in chunks)
    limit?: number;
}>();

const { formatDuration } = useFormatter();

const getProgress = (entry: WatchHistoryEntry) => {
    if (entry.watch.completed || !entry.scene?.duration) return undefined;
    return {
        last_position: entry.watch.last_position,
        duration: entry.scene.duration,
    };
};

const { sceneGridClass, sceneGridStyle } = useGridDensity();

const validEntries = computed(() => props.entries.filter((e) => e.scene));
const shownEntries = computed(() =>
    props.limit === undefined || props.limit >= validEntries.value.length
        ? validEntries.value
        : validEntries.value.slice(0, props.limit),
);
</script>

<template>
    <div :id="`date-${dateKey}`" class="scroll-mt-4">
        <div class="mb-3 flex items-center gap-2">
            <h2 class="text-sm font-medium text-white">{{ dateLabel }}</h2>
            <span
                class="border-border bg-surface text-dim rounded-full border px-2 py-0.5 font-mono
                    text-[10px]"
            >
                {{ entryCount }}
            </span>
        </div>

        <div class="scene-grid grid justify-center" :class="sceneGridClass" :style="sceneGridStyle">
            <HistoryLazyCard
                v-for="entry in shownEntries"
                :key="entry.watch.id"
                v-slot="{ layoutOnly }"
            >
                <SceneCard
                    :scene="entry.scene!"
                    :progress="getProgress(entry)"
                    :completed="entry.watch.completed"
                    :rating="cardData?.ratings?.[entry.scene!.id]"
                    :liked="cardData?.likes?.[entry.scene!.id]"
                    :jizz-count="cardData?.jizz_counts?.[entry.scene!.id]"
                    fluid
                    :layout-only="layoutOnly"
                >
                    <template #footer>
                        <NuxtTime :datetime="new Date(entry.watch.watched_at)" relative />
                        <span v-if="!entry.watch.completed && entry.watch.last_position > 0">
                            {{ formatDuration(entry.watch.last_position) }}
                        </span>
                    </template>
                </SceneCard>
            </HistoryLazyCard>
        </div>
    </div>
</template>
