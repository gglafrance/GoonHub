<script setup lang="ts">
// Free space of the mapped storage paths, the reserve and the disk guard (torrents it
// stopped, started again with "Start them" for torrents:policies holders).
import type { TorrentDiskStatus } from '~/types/torrentOps';

defineProps<{ disk: TorrentDiskStatus }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrentOps();
const perms = useMyPermissions();
const { formatSize } = useFormatter();
const canPolicies = computed(() => perms.has('torrents:policies'));
const busy = ref(false);
const message = ref('');

async function release(storagePathId?: number) {
    busy.value = true;
    message.value = '';
    try {
        const res = await api.releaseDiskGuard(storagePathId);
        message.value = `${res.started} torrent${res.started === 1 ? '' : 's'} started`;
        emit('changed');
    } catch (e) {
        message.value = e instanceof Error ? e.message : 'Failed to start the torrents';
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <div class="glass-panel border-border mb-4 border p-3">
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <h2 class="text-xs font-semibold text-white">Disk space</h2>
            <span class="text-dim text-[11px]">
                Reserve {{ formatSize(disk.reserve) }}
                <template v-if="disk.guard_enabled">
                    · guard stops downloads under {{ formatSize(disk.guard_stop_below) }}, starts
                    them again above {{ formatSize(disk.guard_resume_above) }}
                </template>
                <template v-else> · disk guard off</template>
                <template v-if="disk.auto_pick"> · new torrents go where space is</template>
            </span>
        </div>
        <div class="grid gap-2 md:grid-cols-2 xl:grid-cols-3">
            <div
                v-for="p in disk.paths ?? []"
                :key="p.storage_path_id"
                class="border-border rounded-md border p-2"
            >
                <div class="mb-1 flex items-center justify-between gap-2 text-xs">
                    <span class="truncate text-white">
                        {{ p.name }}
                        <span v-if="p.read_only" class="text-dim">(read-only)</span>
                    </span>
                    <span v-if="p.error" class="text-amber-400">{{ p.error }}</span>
                    <span v-else :class="p.low_space ? 'text-red-400' : 'text-muted'">
                        {{ formatSize(p.free) }} free of {{ formatSize(p.total) }}
                    </span>
                </div>
                <div class="h-1.5 overflow-hidden rounded-full bg-white/5">
                    <div
                        class="h-full rounded-full"
                        :class="p.low_space ? 'bg-red-500' : 'bg-lava/70'"
                        :style="{ width: `${diskUsedPercent(p.free, p.total)}%` }"
                    />
                </div>
                <div
                    v-if="p.guard_stopped"
                    class="mt-1.5 flex items-center justify-between text-[11px] text-amber-400"
                >
                    {{ p.guard_stopped }} download{{ p.guard_stopped === 1 ? '' : 's' }} stopped by
                    the disk guard
                    <button
                        v-if="canPolicies"
                        type="button"
                        class="text-dim hover:text-white disabled:opacity-40"
                        :disabled="busy"
                        @click="release(p.storage_path_id)"
                    >
                        Start them
                    </button>
                </div>
            </div>
        </div>
        <p v-if="message" class="text-dim mt-2 text-[11px]">{{ message }}</p>
    </div>
</template>
