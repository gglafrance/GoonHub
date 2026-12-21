<script setup lang="ts">
import type { TvChannel, TvEntry } from '~/types/tv';

// The programme picked in the TV guide: what it is, when, and what can be done with its video.
const props = defineProps<{
    channel: TvChannel;
    entry: TvEntry;
    now: number;
}>();

const emit = defineEmits<{ tune: []; close: [] }>();

const thumbnail = computed(() => entryThumbnail(props.entry));
const airing = computed(
    () =>
        new Date(props.entry.starts_at).getTime() <= props.now &&
        new Date(props.entry.ends_at).getTime() > props.now,
);
const length = computed(() =>
    formatLength(
        (new Date(props.entry.ends_at).getTime() - new Date(props.entry.starts_at).getTime()) /
            1000,
    ),
);
</script>

<template>
    <div class="glass-panel relative flex flex-col gap-3 p-3 sm:flex-row sm:p-4">
        <img
            v-if="thumbnail"
            :src="thumbnail"
            alt=""
            class="aspect-video w-full rounded-lg bg-black object-contain sm:w-48"
        />
        <div class="min-w-0 flex-1 space-y-2 pr-8">
            <div>
                <p class="text-dim text-[11px]">
                    {{ channel.number }} {{ channel.name }}, {{ entryTimes(entry) }} ({{ length }})
                </p>
                <h3 class="text-sm font-semibold text-white">{{ entryTitle(entry) }}</h3>
            </div>
            <button
                v-if="airing"
                type="button"
                class="bg-lava hover:bg-lava-glow text-on-lava rounded-lg px-3 py-1.5 text-xs
                    font-semibold"
                @click="emit('tune')"
            >
                Watch now
            </button>
            <TvProgrammeActions
                v-if="entry.kind === 'scene' && entry.scene_id"
                :scene-id="entry.scene_id"
            />
        </div>
        <button
            type="button"
            class="text-dim absolute top-3 right-3 hover:text-white"
            title="Close"
            aria-label="Close"
            @click="emit('close')"
        >
            <Icon name="heroicons:x-mark" size="18" />
        </button>
    </div>
</template>
