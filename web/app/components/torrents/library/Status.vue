<script setup lang="ts">
// Library tab header: how many files are linked and verified, the live progress of a link or
// verify task, and the state of the last adoption ("Seed what I already have").
import type { TorrentLibraryResponse } from '~/types/torrentLink';

const props = defineProps<{ data: TorrentLibraryResponse }>();

const task = computed(() => props.data.task);
const taskRunning = computed(() => linkTaskActive(task.value));
const taskName = computed(() =>
    task.value.kind === 'verify' ? 'Verifying pieces' : 'Finding matches',
);
const pct = computed(() => progressPercent(task.value.done, task.value.total));

const adoption = computed(() => props.data.adoption);
const adoptionClasses = computed(() => {
    switch (adoption.value?.state) {
        case 'seeding':
            return 'border-emerald/30 bg-emerald/5 text-emerald';
        case 'stopped':
            return 'border-amber-500/30 bg-amber-500/5 text-amber-400';
        case 'failed':
            return 'border-lava/30 bg-lava/5 text-lava';
        default:
            return 'border-border bg-white/5 text-muted';
    }
});
const adoptionTitle = computed(() => {
    switch (adoption.value?.state) {
        case 'checking':
            return 'qBittorrent is rechecking the adopted files';
        case 'seeding':
            return 'Adopted files verified: the torrent is seeding';
        case 'stopped':
            return 'Recheck incomplete: the torrent stays stopped';
        case 'failed':
            return 'Adoption failed';
        default:
            return '';
    }
});
</script>

<template>
    <div class="space-y-2">
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
            <span class="text-white">
                <span class="font-semibold tabular-nums">{{ data.summary.linked }}</span>
                of {{ data.summary.file_count }} file{{ data.summary.file_count === 1 ? '' : 's' }}
                linked
            </span>
            <span class="text-dim tabular-nums">{{ data.summary.unlinked }} unlinked</span>
            <span class="text-emerald tabular-nums">
                {{ data.summary.verified_full }} fully verified
            </span>
        </div>
        <p v-if="!data.has_metainfo" class="text-dim text-[11px]">
            The .torrent of this torrent is not archived: piece verification is unavailable.
        </p>

        <div v-if="taskRunning" class="border-border bg-surface/40 rounded-lg border p-2.5">
            <div class="mb-1.5 flex items-center justify-between gap-2 text-[11px]">
                <span class="flex items-center gap-1.5 text-white">
                    <Icon name="heroicons:arrow-path" size="12" class="text-lava animate-spin" />
                    {{ task.state === 'queued' ? `${taskName} (queued)` : taskName }}
                </span>
                <span class="text-dim tabular-nums">
                    {{ task.done }}/{{ task.total }} files, {{ task.linked }} linked
                </span>
            </div>
            <div class="bg-border h-1 overflow-hidden rounded-full">
                <div class="bg-lava h-full transition-all" :style="{ width: `${pct}%` }" />
            </div>
        </div>
        <p v-else-if="task.state === 'failed'" class="text-lava text-[11px]">
            {{ taskName }} failed{{ task.error ? `: ${task.error}` : '' }}
        </p>
        <p v-else-if="task.state === 'done'" class="text-dim text-[11px]">
            {{ task.kind === 'verify' ? 'Last verification' : 'Last search' }}:
            {{ task.done }} file{{ task.done === 1 ? '' : 's' }} checked,
            {{ task.linked }} linked<template v-if="task.finished_at">
                (<NuxtTime :datetime="task.finished_at" relative />)</template
            >
        </p>

        <div v-if="adoption" class="rounded-lg border px-3 py-2 text-xs" :class="adoptionClasses">
            <p class="flex items-center gap-1.5 font-medium">
                <Icon
                    v-if="adoption.state === 'checking'"
                    name="heroicons:arrow-path"
                    size="12"
                    class="animate-spin"
                />
                {{ adoptionTitle }}
            </p>
            <p v-if="adoption.message" class="text-muted mt-0.5 text-[11px]">
                {{ adoption.message }}
            </p>
            <p class="text-dim mt-0.5 text-[11px]">
                {{ adoption.adopted.length }} adopted<template v-if="adoption.failed.length">
                    , {{ adoption.failed.length }} failed the recheck</template
                >
                <template v-if="adoption.updated_at">
                    &middot; <NuxtTime :datetime="adoption.updated_at" relative />
                </template>
            </p>
        </div>
    </div>
</template>
