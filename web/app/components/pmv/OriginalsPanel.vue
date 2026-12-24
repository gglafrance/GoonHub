<script setup lang="ts">
import type { PmvProject } from '~/types/pmv';
import type { PmvPlayer } from '~/composables/usePmvPlayer';

// "Original videos" of a PMV, over its player (docs/PMV.md): the excerpt on screen with a link
// to the same moment of its video, then every video used, with its excerpts.
const props = defineProps<{ project: PmvProject; player: PmvPlayer }>();
const emit = defineEmits<{ close: [] }>();

const videos = computed(() => pmvSourceVideos(props.project.cuts));
const current = computed(() =>
    props.project.cuts.find((c) => c.id === props.player.shownCutId.value),
);
const sceneOf = (id: number) => props.project.scenes[id];
const titleOf = (id: number) => sceneOf(id)?.title || (sceneOf(id) ? 'Untitled' : 'Removed video');

// The original opens in a new tab: the PMV waits here
const pausePmv = () => {
    if (props.player.playing.value) props.player.toggle();
};
</script>

<template>
    <aside
        class="border-border bg-panel/95 flex flex-col overflow-hidden rounded-xl border shadow-2xl
            backdrop-blur-md"
        aria-label="Original videos"
    >
        <header class="flex items-center justify-between gap-2 px-3.5 pt-3 pb-2">
            <h2 class="text-sm font-semibold text-white">
                Original videos
                <span class="text-dim ml-1 font-mono text-[11px]">{{ videos.length }}</span>
            </h2>
            <button
                type="button"
                class="text-dim hover:text-white"
                aria-label="Close"
                @click="emit('close')"
            >
                <Icon name="heroicons:x-mark" size="16" />
            </button>
        </header>

        <section v-if="current" class="border-border border-y bg-white/[0.03] px-3.5 py-3">
            <p class="text-lava mb-2 text-[10px] font-semibold tracking-wide uppercase">
                On screen now
            </p>
            <div class="flex items-start gap-3">
                <PmvMomentThumb
                    class="w-28 shrink-0"
                    :scene-id="current.scene_id"
                    :marker-id="current.marker_id"
                    :media="project"
                />
                <div class="min-w-0 flex-1">
                    <p class="line-clamp-2 text-xs font-medium break-words text-white">
                        {{ titleOf(current.scene_id) }}
                    </p>
                    <p class="text-dim mt-0.5 text-[11px]">
                        <span v-if="current.label">{{ current.label }}, </span>at
                        <span class="font-mono">{{ formatPmvTime(current.src_in) }}</span>
                    </p>
                    <NuxtLink
                        v-if="sceneOf(current.scene_id)"
                        :to="pmvOriginalPath(current)"
                        target="_blank"
                        class="bg-lava hover:bg-lava-glow mt-2 inline-flex items-center gap-1.5
                            rounded-lg px-2.5 py-1 text-[11px] font-semibold text-white"
                        @click="pausePmv"
                    >
                        <Icon name="heroicons:arrow-top-right-on-square" size="12" />
                        Watch the original
                    </NuxtLink>
                </div>
            </div>
        </section>

        <ul class="min-h-0 flex-1 space-y-1 overflow-y-auto p-2">
            <li
                v-for="video in videos"
                :key="video.sceneId"
                class="rounded-lg p-1.5"
                :class="current?.scene_id === video.sceneId ? 'bg-white/[0.06]' : ''"
            >
                <div class="flex items-center gap-2.5">
                    <PmvMomentThumb
                        class="w-16 shrink-0"
                        :scene-id="video.sceneId"
                        :media="project"
                    />
                    <div class="min-w-0 flex-1">
                        <NuxtLink
                            v-if="sceneOf(video.sceneId)"
                            :to="pmvOriginalPath(video.cuts[0]!)"
                            target="_blank"
                            class="hover:text-lava line-clamp-2 text-xs break-words text-white"
                            :title="`Watch ${titleOf(video.sceneId)}`"
                            @click="pausePmv"
                        >
                            {{ titleOf(video.sceneId) }}
                        </NuxtLink>
                        <p v-else class="text-dim text-xs italic">Removed video</p>
                        <p class="text-dim text-[10px]">
                            {{ video.cuts.length }}
                            {{ video.cuts.length === 1 ? 'excerpt' : 'excerpts' }},
                            {{ Math.round(video.shown) }} s
                        </p>
                    </div>
                </div>
                <!-- Its excerpts: jump to them in the PMV -->
                <div class="mt-1.5 flex flex-wrap gap-1">
                    <button
                        v-for="cut in video.cuts"
                        :key="cut.id"
                        type="button"
                        class="max-w-full truncate rounded-md border px-1.5 py-0.5 text-[10px]
                            transition-colors hover:text-white"
                        :class="
                            cut.id === current?.id
                                ? 'border-lava/50 bg-lava/15 text-white'
                                : 'border-border text-dim'
                        "
                        :title="`Go to ${formatPmvTime(cut.start)} of the PMV`"
                        @click="player.seek(cut.start)"
                    >
                        <span class="font-mono">{{ formatPmvTime(cut.start) }}</span>
                        <span v-if="cut.label" class="ml-1">{{ cut.label }}</span>
                    </button>
                </div>
            </li>
        </ul>
    </aside>
</template>
