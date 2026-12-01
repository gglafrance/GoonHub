<script setup lang="ts">
// Stream-aware throttling: qBittorrent's alternative speed limits (written to its preferences
// on save) while GoonHub serves videos, and back after the idle delay. GoonHub only undoes
// its own change, and does nothing while qBittorrent's own scheduler is on.
import type { TorrentOpsConfig, TorrentThrottleStatus } from '~/types/torrentOps';

defineProps<{ status: TorrentThrottleStatus | null }>();
const form = defineModel<TorrentOpsConfig>({ required: true });

const input =
    'border-border bg-surface focus:border-lava/40 w-24 rounded-md border px-2 py-1 text-xs text-white outline-none';
</script>

<template>
    <section class="border-border border-t pt-4">
        <h4 class="text-xs font-semibold text-white">Throttling while videos play</h4>
        <p class="text-dim mb-2 text-[11px]">
            While GoonHub streams a video, qBittorrent switches to its alternative speed limits;
            they go back off after the idle delay. A manual toggle is never fought: limits you
            turned on stay on, limits you turned off stay off until the streams stop.
        </p>
        <p
            v-if="status?.scheduler_enabled"
            class="mb-2 rounded-md border border-amber-500/30 bg-amber-500/5 px-2 py-1 text-[11px]
                text-amber-400"
        >
            qBittorrent's own speed scheduler is on: it controls the alternative limits, GoonHub
            does nothing while it is enabled.
        </p>
        <label class="mb-1.5 flex items-center gap-2 text-xs text-white">
            <input v-model="form.throttle_enabled" type="checkbox" class="accent-lava" />
            Use the alternative speed limits while videos play
        </label>
        <div class="mt-2 flex flex-wrap gap-4">
            <label class="text-dim flex flex-col gap-1 text-[11px]">
                Download limit
                <span class="flex items-center gap-1">
                    <input
                        v-model.number="form.throttle_alt_dl_kib"
                        type="number"
                        min="0"
                        :class="input"
                    />
                    KiB/s
                </span>
            </label>
            <label class="text-dim flex flex-col gap-1 text-[11px]">
                Upload limit
                <span class="flex items-center gap-1">
                    <input
                        v-model.number="form.throttle_alt_up_kib"
                        type="number"
                        min="0"
                        :class="input"
                    />
                    KiB/s
                </span>
            </label>
            <label class="text-dim flex flex-col gap-1 text-[11px]">
                Back after
                <span class="flex items-center gap-1">
                    <input
                        v-model.number="form.throttle_idle_seconds"
                        type="number"
                        min="10"
                        :class="input"
                    />
                    s without streams
                </span>
            </label>
        </div>
        <p class="text-dim mt-1 text-[11px]">0 = unlimited. Written to qBittorrent on save.</p>
        <p v-if="status" class="text-dim mt-2 text-[11px]">
            Now: alternative limits {{ status.alt_on ? 'on' : 'off' }}
            <template v-if="status.engaged">(turned on by GoonHub)</template>
            <template v-else-if="status.suppressed">(turned off by hand while streaming)</template>
            · {{ status.active_streams }} stream{{ status.active_streams === 1 ? '' : 's' }}
            <template v-if="status.error"> · {{ status.error }}</template>
        </p>
    </section>
</template>
