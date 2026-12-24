<script setup lang="ts">
import type { PmvProject } from '~/types/pmv';

// Full-screen player of a PMV (docs/PMV.md), for its owner and for those it is shared with.
definePageMeta({ middleware: ['auth'], permissions: ['pmv:use'] });

const route = useRoute();
const { fetchProject, projectAudioUrl } = useApiPmv();
const pmv = usePmvStore();
const uuid = route.params.uuid as string;

const project = shallowRef<PmvProject | null>(null);
const error = ref('');
const root = ref<HTMLElement | null>(null);
useHead({ title: () => project.value?.name ?? 'PMV' });

const player = usePmvPlayer(() =>
    project.value
        ? {
              cuts: project.value.cuts,
              media: { scenes: project.value.scenes, markers: project.value.markers },
              rhythm: project.value.track.rhythm,
              settings: project.value.settings,
          }
        : null,
);

onMounted(async () => {
    try {
        // The limits first: they size the pool of the player
        const [loaded] = await Promise.all([fetchProject(uuid), pmv.refresh()]);
        project.value = loaded;
    } catch (e) {
        error.value = (e as Error).message;
    }
});

const broken = computed(() =>
    project.value ? brokenCuts(project.value.cuts, project.value.scenes).length : 0,
);
const playable = computed(() => !!project.value && broken.value < project.value.cuts.length);

// Controls out of the way while it plays
const active = ref(true);
let idle: ReturnType<typeof setTimeout> | null = null;
const wake = () => {
    active.value = true;
    if (idle) clearTimeout(idle);
    idle = setTimeout(() => (active.value = false), 2500);
};
const showControls = computed(() => active.value || showOriginals.value || !player.playing.value);

const canFullscreen = import.meta.client && !!document.fullscreenEnabled;
const toggleFullscreen = () => {
    if (document.fullscreenElement) void document.exitFullscreen();
    else void root.value?.requestFullscreen();
};
// Where the excerpts come from
const showOriginals = ref(false);
usePmvShortcuts(player, {
    f: () => canFullscreen && toggleFullscreen(),
    i: () => (showOriginals.value = !showOriginals.value),
    Escape: () => (showOriginals.value = false),
});

onMounted(wake);
onBeforeUnmount(() => {
    if (idle) clearTimeout(idle);
});
</script>

<template>
    <div
        ref="root"
        class="fixed inset-0 z-60 bg-black"
        :class="{ 'cursor-none': !showControls }"
        @pointermove="wake"
        @pointerdown="wake"
    >
        <div v-if="error || (project && !playable)" class="mx-auto max-w-md p-6 pt-24">
            <UiErrorAlert
                :message="error || 'None of the scenes of this PMV can be played anymore.'"
            />
            <NuxtLink to="/pmv" class="text-dim mt-4 inline-block text-xs hover:text-white">
                Back to the PMVs
            </NuxtLink>
        </div>
        <div v-else-if="!project" class="flex h-full items-center justify-center">
            <LoadingSpinner label="Loading..." />
        </div>
        <PmvStage v-else class="h-full w-full" :player="player" :audio-url="projectAudioUrl(uuid)">
            <div
                class="absolute inset-x-0 top-0 flex items-center gap-3 bg-gradient-to-b
                    from-black/70 to-transparent p-4 transition-opacity"
                :class="showControls ? 'opacity-100' : 'pointer-events-none opacity-0'"
            >
                <NuxtLink
                    to="/pmv"
                    class="text-white/80 hover:text-white"
                    aria-label="Back to the PMVs"
                >
                    <Icon name="heroicons:arrow-left" size="20" />
                </NuxtLink>
                <div class="min-w-0">
                    <h1 class="truncate text-sm font-semibold text-white">{{ project.name }}</h1>
                    <p class="truncate text-[11px] text-white/60">
                        {{ project.track.name }}
                        <template v-if="!project.mine"> by {{ project.owner.username }}</template>
                    </p>
                </div>
                <span v-if="broken" class="text-lava ml-auto text-[11px]">
                    {{ broken }} cut{{ broken > 1 ? 's' : '' }} replaced: scene removed
                </span>
                <NuxtLink
                    v-if="project.mine"
                    :to="pmvEditPath(uuid)"
                    class="rounded-lg bg-white/10 px-3 py-1.5 text-xs text-white hover:bg-white/20"
                    :class="{ 'ml-auto': !broken }"
                >
                    Edit
                </NuxtLink>
            </div>
            <div
                class="absolute inset-x-0 bottom-0 space-y-2 bg-gradient-to-t from-black/80
                    to-transparent p-4 transition-opacity"
                :class="showControls ? 'opacity-100' : 'pointer-events-none opacity-0'"
            >
                <PmvPlaybackReport v-if="project.mine && !player.playing.value" :player="player" />
                <PmvPlayerControls :player="player" :duration="project.track.duration">
                    <button
                        type="button"
                        class="flex h-9 w-9 shrink-0 items-center justify-center hover:text-white"
                        :class="showOriginals ? 'text-lava' : 'text-dim'"
                        title="Original videos (I)"
                        aria-label="Original videos"
                        :aria-expanded="showOriginals"
                        @click="showOriginals = !showOriginals"
                    >
                        <Icon name="heroicons:information-circle" size="18" />
                    </button>
                    <button
                        v-if="canFullscreen"
                        type="button"
                        class="text-dim flex h-9 w-9 shrink-0 items-center justify-center
                            hover:text-white"
                        aria-label="Full screen"
                        @click="toggleFullscreen"
                    >
                        <Icon name="heroicons:arrows-pointing-out" size="16" />
                    </button>
                </PmvPlayerControls>
            </div>
            <PmvOriginalsPanel
                v-if="showOriginals"
                class="absolute top-16 right-4 bottom-20 z-10 w-88 max-w-[calc(100%-2rem)]"
                :project="project"
                :player="player"
                @close="showOriginals = false"
            />
        </PmvStage>
    </div>
</template>
