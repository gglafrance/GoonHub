<script setup lang="ts">
// Torrent health (docs/TORRENTS.md, "Health"): counts of the last background check, free
// space and disk guard, and the drill-down list of the chosen kind with its repairs. The
// check runs on the server (directory listings only); the page follows it live.
import type { TorrentHealthKind, TorrentHealthSummary } from '~/types/torrentOps';

definePageMeta({
    middleware: 'auth',
    permissions: ['torrents:health'],
});

useHead({ title: 'Torrent health' });

const api = useApiTorrentOps();
const route = useRoute();
const router = useRouter();

const summary = ref<TorrentHealthSummary | null>(null);
const error = ref('');
const queued = ref(false);
// bumped when a check ends: the list reloads
const version = ref(0);

const kind = computed<TorrentHealthKind>({
    get: () => {
        const k = route.query.kind;
        return TORRENT_HEALTH_KINDS.some((d) => d.id === k)
            ? (k as TorrentHealthKind)
            : 'missing_files';
    },
    set: (k) => router.replace({ query: { ...route.query, kind: k } }),
});

async function load() {
    try {
        summary.value = await api.getHealth();
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the health check';
    }
}

async function run(orphans: boolean) {
    error.value = '';
    try {
        await api.runHealth(orphans);
        queued.value = true;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to start the check';
    }
}

const running = computed(() => queued.value || summary.value?.running === true);

let unsub: (() => void) | null = null;
onMounted(() => {
    load();
    unsub = onSSEEvent(TORRENT_HEALTH_EVENT, (e) => {
        const d = (e.data ?? {}) as { running?: boolean };
        if (d.running) {
            if (summary.value) summary.value = { ...summary.value, running: true };
            return;
        }
        queued.value = false;
        version.value++;
        load();
    });
});
onBeforeUnmount(() => unsub?.());

const btn =
    'border-border text-muted hover:border-lava/30 flex items-center gap-1.5 rounded-md border px-2.5 py-1 text-xs transition-colors hover:text-white disabled:opacity-40';
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-6 sm:px-5">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
            <div>
                <h1 class="text-lg font-semibold text-white">Torrent health</h1>
                <p class="text-dim text-xs">
                    <template v-if="summary?.checked_at">
                        Checked <NuxtTime :datetime="summary.checked_at" relative /> in
                        {{ (summary.duration_ms / 1000).toFixed(1) }} s<template
                            v-if="summary.interval_minutes"
                        >
                            , every {{ summary.interval_minutes }} min</template
                        >
                    </template>
                    <template v-else-if="summary">Not checked yet</template>
                </p>
            </div>
            <div class="flex gap-2">
                <button type="button" :class="btn" :disabled="running" @click="run(false)">
                    <Icon
                        name="heroicons:arrow-path"
                        size="13"
                        :class="{ 'animate-spin': running }"
                    />
                    {{ running ? 'Checking...' : 'Check now' }}
                </button>
                <button
                    type="button"
                    :class="btn"
                    :disabled="running"
                    title="Also list the files under the save paths that belong to no torrent"
                    @click="run(true)"
                >
                    <Icon name="heroicons:document-magnifying-glass" size="13" />
                    Check with orphans
                </button>
            </div>
        </div>
        <TorrentsPageNav />

        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava mb-3 rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <div
            v-for="(e, i) in summary?.errors ?? []"
            :key="i"
            class="mb-3 rounded-lg border border-amber-500/20 bg-amber-500/5 px-3 py-2 text-xs
                text-amber-400"
        >
            {{ e }}
        </div>

        <template v-if="summary">
            <TorrentsHealthDisk v-if="summary.disk" :disk="summary.disk" @changed="load" />
            <TorrentsHealthSummary v-model:kind="kind" :summary="summary" />
            <TorrentsHealthItems
                :key="`${kind}-${version}`"
                :kind="kind"
                :orphans="summary.orphans"
                @repaired="load"
            />
        </template>
        <div v-else-if="!error" class="text-dim p-8 text-center text-sm">Loading...</div>
    </div>
</template>
