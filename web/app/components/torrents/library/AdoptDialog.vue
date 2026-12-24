<script setup lang="ts">
// "Seed what I already have" (torrents:link): for a torrent whose files are missing at its
// location but exist in the library. A dry run shows the plan (files, entries renamed inside
// qBittorrent, refusals, warnings), then the user confirms to apply it.
import type { TorrentAdoptionPlan } from '~/types/torrentLink';

const props = defineProps<{ visible: boolean; torrentId: number }>();
const emit = defineEmits<{ close: []; applied: [] }>();

const api = useApiTorrentLink();
const plan = ref<TorrentAdoptionPlan | null>(null);
const loading = ref(false);
const applying = ref(false);
const error = ref('');
const start = ref(true);
const deselectFailed = ref(true);

async function dryRun() {
    loading.value = true;
    error.value = '';
    plan.value = null;
    try {
        plan.value = await api.adopt(props.torrentId, { dry_run: true });
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to prepare the adoption';
    } finally {
        loading.value = false;
    }
}

watch(
    () => props.visible,
    (v) => {
        if (v) dryRun();
    },
);

const canApply = computed(
    () => !!plan.value?.ok && plan.value.files.length > 0 && !loading.value && !applying.value,
);
const renamed = computed(() => plan.value?.files.filter((f) => f.rename).length ?? 0);

async function apply() {
    if (!canApply.value) return;
    applying.value = true;
    error.value = '';
    try {
        const res = await api.adopt(props.torrentId, {
            dry_run: false,
            start: start.value,
            deselect_failed: deselectFailed.value,
        });
        if (res.applied) emit('applied');
        else plan.value = res;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to apply the adoption';
    } finally {
        applying.value = false;
    }
}

function onKey(e: KeyboardEvent) {
    if (props.visible && e.key === 'Escape') emit('close');
}
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/70
                p-2 backdrop-blur-sm sm:items-center sm:p-6"
            @click.self="emit('close')"
        >
            <div class="glass-panel border-border w-full max-w-2xl border p-4 sm:p-5">
                <div class="mb-2 flex items-center justify-between">
                    <h3 class="text-sm font-semibold text-white">Seed what I already have</h3>
                    <button
                        type="button"
                        class="text-dim hover:text-white"
                        aria-label="Close"
                        @click="emit('close')"
                    >
                        <Icon name="heroicons:x-mark" size="18" />
                    </button>
                </div>
                <p class="text-dim mb-3 text-xs">
                    GoonHub never moves or renames your media. It only points this torrent's own
                    missing entries at the existing library files, then qBittorrent rechecks them.
                    The torrent is started only if the recheck finds 100% of the wanted data;
                    otherwise it stays stopped and the files that failed are deselected.
                </p>
                <div v-if="loading" class="text-dim py-6 text-center text-xs">
                    Preparing the plan...
                </div>
                <TorrentsLibraryAdoptPlan v-else-if="plan" :plan="plan" :renamed="renamed" />
                <div v-if="plan?.ok && plan.files.length" class="mt-3 space-y-1.5 text-xs">
                    <label class="flex items-start gap-2 text-white">
                        <input v-model="start" type="checkbox" class="accent-lava mt-0.5" />
                        <span>
                            Start seeding when the recheck finds all the wanted data
                            <span class="text-dim block text-[11px]">
                                Unticked: the torrent stays stopped after the recheck.
                            </span>
                        </span>
                    </label>
                    <label class="flex items-start gap-2 text-white">
                        <input
                            v-model="deselectFailed"
                            type="checkbox"
                            class="accent-lava mt-0.5"
                        />
                        <span>
                            Deselect the files that fail the recheck
                            <span class="text-dim block text-[11px]">
                                So that qBittorrent does not download over them.
                            </span>
                        </span>
                    </label>
                </div>
                <p v-if="error" class="text-lava mt-3 text-xs">{{ error }}</p>
                <div class="mt-4 flex justify-end gap-2">
                    <button
                        type="button"
                        class="text-dim rounded-lg px-3 py-1.5 text-xs hover:text-white"
                        :disabled="applying"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        type="button"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                            font-semibold text-white disabled:cursor-not-allowed
                            disabled:opacity-40"
                        :disabled="!canApply"
                        @click="apply"
                    >
                        {{
                            applying
                                ? 'Applying...'
                                : `Adopt ${plan?.files.length ?? 0} file${plan?.files.length === 1 ? '' : 's'}`
                        }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
