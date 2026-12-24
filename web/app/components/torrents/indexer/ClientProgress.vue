<script setup lang="ts">
// Progress of a qBittorrent torrent not complete yet: percentage, speed and a thin bar along
// the bottom of the row (the row is `relative`).
import type { TrackerClientMatch } from '~/types/trackerIndex';
import type { TrackerClientStatus } from '~/utils/trackerIndex';

defineProps<{ client: TrackerClientMatch; status: TrackerClientStatus }>();
</script>

<template>
    <template v-if="status.kind !== 'done'">
        <div class="text-emerald absolute right-3 bottom-1 text-[10px] tabular-nums">
            {{ status.percent }}%<template v-if="client.dlspeed > 0">
                · {{ formatSpeed(client.dlspeed) }}</template
            >
        </div>
        <div class="bg-emerald/15 absolute inset-x-0 bottom-0 h-0.5" aria-hidden="true">
            <div
                class="bg-emerald h-full transition-all"
                :style="{ width: `${status.percent}%` }"
            />
        </div>
    </template>
</template>
