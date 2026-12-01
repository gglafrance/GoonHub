<script setup lang="ts">
// "What the rotation would do now" (dry run, nothing changes) and "Run now".
import type { SeedPlanItem, SeedRunResult } from '~/types/torrentSeeding';

const emit = defineEmits<{ ran: [] }>();

const api = useApiTorrentSeeding();
const result = ref<SeedRunResult | null>(null);
const busy = ref(false);
const error = ref('');
const confirmRun = ref(false);
const ranAt = ref('');

async function preview() {
    busy.value = true;
    error.value = '';
    try {
        result.value = await api.preview();
        ranAt.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to compute the preview';
    } finally {
        busy.value = false;
    }
}

async function run() {
    confirmRun.value = false;
    busy.value = true;
    error.value = '';
    try {
        result.value = await api.runNow();
        ranAt.value = new Date().toISOString();
        emit('ran');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The run failed';
    } finally {
        busy.value = false;
    }
}

const lists = computed(() => {
    const p = result.value?.plan;
    if (!p) return [];
    return [
        { id: 'start', title: `Start (${p.start.length})`, items: p.start, cls: 'text-emerald' },
        { id: 'stop', title: `Stop (${p.stop.length})`, items: p.stop, cls: 'text-amber-400' },
        {
            id: 'overrides',
            title: `Manual changes detected (${p.overrides.length})`,
            items: p.overrides as SeedPlanItem[],
            cls: 'text-muted',
        },
    ].filter((l) => l.items.length > 0);
});
</script>

<template>
    <div class="glass-panel space-y-3 p-5">
        <div class="flex flex-wrap items-start justify-between gap-2">
            <div>
                <h3 class="text-sm font-semibold text-white">What the rotation would do now</h3>
                <p class="text-dim mt-0.5 text-[11px]">
                    A dry run with the saved settings: nothing changes in qBittorrent.
                </p>
            </div>
            <div class="flex gap-2">
                <button
                    type="button"
                    class="border-border text-muted hover:border-lava/30 rounded-md border px-3 py-1
                        text-xs hover:text-white disabled:opacity-40"
                    :disabled="busy"
                    @click="preview"
                >
                    Preview
                </button>
                <button
                    type="button"
                    class="border-lava/40 text-lava hover:bg-lava/10 rounded-md border px-3 py-1
                        text-xs disabled:opacity-40"
                    :disabled="busy"
                    @click="confirmRun = true"
                >
                    Run now
                </button>
            </div>
        </div>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
        <template v-if="result">
            <p class="text-xs text-white">
                <template v-if="ranAt">Applied: </template>
                {{ result.plan.active_now }} seeding now, {{ result.plan.active_after }} after (cap
                {{ result.plan.cap }}): {{ result.plan.start.length }} to start,
                {{ result.plan.stop.length }} to stop.
            </p>
            <div class="overflow-x-auto">
                <table class="w-full text-left text-[11px]">
                    <thead>
                        <tr
                            class="text-dim border-border border-b text-[10px] tracking-wider
                                uppercase"
                        >
                            <th class="pr-3 pb-1 font-medium">Tracker</th>
                            <th class="pr-3 pb-1 text-right font-medium">Seeding now</th>
                            <th class="pr-3 pb-1 text-right font-medium">After</th>
                            <th class="pr-3 pb-1 text-right font-medium">Cap</th>
                            <th class="pr-3 pb-1 text-right font-medium">Candidates</th>
                            <th class="pb-1 text-right font-medium">Below the minimum</th>
                        </tr>
                    </thead>
                    <tbody>
                        <tr
                            v-for="t in result.plan.trackers"
                            :key="t.tracker_host"
                            class="border-border/50 border-b"
                        >
                            <td class="py-1 pr-3 text-white">
                                {{ t.tracker_host || '(no tracker)' }}
                            </td>
                            <td class="py-1 pr-3 text-right tabular-nums">{{ t.active_now }}</td>
                            <td class="py-1 pr-3 text-right tabular-nums">{{ t.active_after }}</td>
                            <td class="py-1 pr-3 text-right tabular-nums">{{ t.cap || '-' }}</td>
                            <td class="py-1 pr-3 text-right tabular-nums">{{ t.candidates }}</td>
                            <td class="py-1 text-right tabular-nums">{{ t.hnr_needed }}</td>
                        </tr>
                    </tbody>
                </table>
            </div>
            <details
                v-for="l in lists"
                :key="l.id"
                class="text-[11px]"
                :open="l.items.length <= 20"
            >
                <summary class="cursor-pointer font-medium" :class="l.cls">{{ l.title }}</summary>
                <ul class="mt-1 space-y-0.5">
                    <li v-for="it in l.items" :key="l.id + it.torrent_id" class="flex gap-2">
                        <NuxtLink
                            :to="`/torrents/${it.id}?tab=seeding`"
                            class="min-w-0 flex-1 truncate text-white hover:underline"
                        >
                            {{ it.name }}
                        </NuxtLink>
                        <span class="text-dim shrink-0">{{ seedReasonLabel(it.reason) }}</span>
                    </li>
                </ul>
            </details>
        </template>
        <UiConfirmModal
            :visible="confirmRun"
            title="Run the rotation now?"
            confirm-label="Run"
            icon="heroicons:play"
            @close="confirmRun = false"
            @confirm="run"
        >
            <p>
                Starts and stops torrents in qBittorrent now (even while the rotation is off).
                Nothing is deleted nor moved.
            </p>
        </UiConfirmModal>
    </div>
</template>
