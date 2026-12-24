<script setup lang="ts">
import type { PmvSettings, PmvSource, PmvTrack, PmvTrackItem } from '~/types/pmv';
import { browserPlaysHevc } from '~/utils/playbackPlan';

// Creation of a PMV (docs/PMV.md): music, excerpts, style, then a first edit ready to play.
// `?source=` gives a first source ("Make a PMV" buttons).
definePageMeta({ middleware: ['auth'], permissions: ['pmv:use'] });
useHead({ title: 'New PMV' });

const route = useRoute();
const router = useRouter();
const pmv = usePmvStore();
const { fetchTracks, createProject } = useApiPmv();

const STEPS = ['Music', 'Excerpts', 'Style'] as const;
const step = ref(0);

const tracks = ref<PmvTrackItem[]>([]);
const trackUuid = ref('');
const first = readPmvSource(route.query.source);
const sources = ref<PmvSource[]>(first ? [first] : []);
const settings = ref<PmvSettings>(defaultPmvSettings());
const name = ref('');
const creating = ref(false);
const error = ref('');

const loadTracks = async () => {
    try {
        tracks.value = await fetchTracks();
    } catch (e) {
        error.value = (e as Error).message;
    }
};
onMounted(() => {
    void pmv.refresh();
    void loadTracks();
});

const next = () => {
    // The excerpts were already chosen by the button that opened the page
    step.value = step.value === 0 && first && sources.value.length ? 2 : step.value + 1;
};
const onUploaded = async (track: PmvTrack) => {
    await loadTracks();
    trackUuid.value = track.uuid;
    next();
};

const track = computed(() => tracks.value.find((t) => t.uuid === trackUuid.value));
const done = computed(() => [!!track.value, sources.value.length > 0, true]);
const reachable = (i: number) => done.value.slice(0, i).every(Boolean);
const labels = computed(() => sources.value.flatMap((s) => s.labels ?? []));

const create = async () => {
    if (creating.value || !reachable(2)) return;
    creating.value = true;
    error.value = '';
    try {
        const project = await createProject({
            name: name.value.trim() || undefined,
            track_uuid: trackUuid.value,
            sources: sources.value,
            settings: settings.value,
            hevc: browserPlaysHevc(),
        });
        void pmv.refresh();
        await router.push(pmvEditPath(project.uuid));
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        creating.value = false;
    }
};
const primaryClass = `bg-lava hover:bg-lava-glow inline-flex items-center gap-1.5 rounded-lg px-4
    py-2 text-xs font-semibold text-white transition-all disabled:cursor-not-allowed
    disabled:opacity-50`;
</script>

<template>
    <div class="mx-auto max-w-4xl space-y-5 px-4 py-5 sm:px-5">
        <div class="flex items-center gap-3">
            <NuxtLink to="/pmv" class="text-dim hover:text-white" aria-label="Back to the PMVs">
                <Icon name="heroicons:arrow-left" size="18" />
            </NuxtLink>
            <h1 class="text-lg font-semibold text-white">New PMV</h1>
        </div>

        <UiErrorAlert
            v-if="!pmv.enabled"
            message="The PMV generator is turned off on this server."
        />
        <template v-else>
            <ol class="flex gap-2">
                <li v-for="(label, i) in STEPS" :key="label" class="flex-1">
                    <button
                        type="button"
                        class="w-full border-t-2 pt-2 text-left text-xs font-medium
                            disabled:cursor-not-allowed"
                        :class="
                            i === step
                                ? 'border-lava text-white'
                                : done[i] && i < step
                                  ? 'border-lava/40 text-dim hover:text-white'
                                  : 'border-border text-dim'
                        "
                        :disabled="!reachable(i)"
                        :aria-current="i === step ? 'step' : undefined"
                        @click="step = i"
                    >
                        {{ i + 1 }}. {{ label }}
                    </button>
                </li>
            </ol>

            <section v-if="step === 0" class="space-y-4">
                <PmvTrackUpload @uploaded="onUploaded" />
                <template v-if="tracks.length">
                    <h2 class="text-sm font-medium text-white">Or one of your musics</h2>
                    <PmvTrackList v-model="trackUuid" v-model:tracks="tracks" selectable />
                </template>
            </section>

            <section v-else-if="step === 1" class="space-y-3">
                <p class="text-dim text-xs">
                    Everything you add is mixed. Markers with an end are used as they are; in videos
                    without markers, the parts you replay the most and your jizz moments come first.
                </p>
                <PmvSourcesEditor v-model="sources" />
            </section>

            <section v-else class="space-y-4">
                <PmvStyleForm v-model="settings" :labels="labels" />
                <label class="block space-y-1 text-xs">
                    <span class="text-dim">Name (optional)</span>
                    <input
                        v-model="name"
                        maxlength="100"
                        :placeholder="track?.name"
                        class="border-border bg-void/80 focus:border-lava/40 w-full rounded-lg
                            border px-3.5 py-2.5 text-sm text-white focus:outline-none"
                    />
                </label>
            </section>

            <UiErrorAlert v-if="error" :message="error" />
            <div class="flex justify-end">
                <button
                    v-if="step < 2"
                    type="button"
                    :class="primaryClass"
                    :disabled="!done[step]"
                    @click="next"
                >
                    Next
                </button>
                <button
                    v-else
                    type="button"
                    :class="primaryClass"
                    :disabled="creating"
                    @click="create"
                >
                    <Icon name="heroicons:sparkles" size="14" />
                    {{ creating ? 'Cutting on the beat...' : 'Make the PMV' }}
                </button>
            </div>
        </template>
    </div>
</template>
