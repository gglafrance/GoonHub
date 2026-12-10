<script setup lang="ts">
// Path mappings: a qBittorrent save path root (container side) to a GoonHub storage path. The
// longest matching prefix wins; new torrents are saved under the root mapped to the chosen
// storage path.
import type { StoragePath } from '~/types/storage';
import type { TorrentPathMapping } from '~/types/torrents';

defineProps<{ storagePaths: StoragePath[] }>();
const mappings = defineModel<TorrentPathMapping[]>({ required: true });

function add(storagePaths: StoragePath[]) {
    mappings.value = [
        ...mappings.value,
        { qbit_path: '', storage_path_id: storagePaths[0]?.id ?? 0 },
    ];
}
function remove(i: number) {
    mappings.value = mappings.value.filter((_, j) => j !== i);
}
function patch(i: number, p: Partial<TorrentPathMapping>) {
    mappings.value = mappings.value.map((m, j) => (j === i ? { ...m, ...p } : m));
}

const input =
    'border-border bg-surface focus:border-lava/40 rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <div class="glass-panel p-5">
        <div class="mb-3 flex items-center justify-between gap-3">
            <div>
                <h3 class="text-sm font-semibold text-white">Path mappings</h3>
                <p class="text-dim mt-0.5 text-[11px]">
                    Where qBittorrent's save paths are in GoonHub, e.g. /downloads2 (qBittorrent) is
                    storage path "data2". The longest matching path wins.
                </p>
            </div>
            <button
                type="button"
                class="border-border text-muted hover:border-lava/30 shrink-0 rounded-md border px-3
                    py-1 text-[11px] hover:text-white"
                @click="add(storagePaths)"
            >
                Add mapping
            </button>
        </div>
        <p v-if="mappings.length === 0" class="text-dim py-4 text-center text-xs">
            No mapping: torrents cannot be added nor linked to the library.
        </p>
        <div v-for="(m, i) in mappings" :key="i" class="mb-2 flex flex-wrap items-center gap-2">
            <input
                :value="m.qbit_path"
                placeholder="/downloads"
                :class="[input, 'min-w-48 flex-1 font-mono']"
                aria-label="qBittorrent path"
                @input="patch(i, { qbit_path: ($event.target as HTMLInputElement).value })"
            />
            <Icon name="heroicons:arrow-right" size="14" class="text-dim" />
            <select
                :value="m.storage_path_id"
                :class="[input, 'min-w-48 flex-1']"
                aria-label="Storage path"
                @change="
                    patch(i, {
                        storage_path_id: Number(($event.target as HTMLSelectElement).value),
                    })
                "
            >
                <option v-for="p in storagePaths" :key="p.id" :value="p.id">
                    {{ p.name }} ({{ p.path }}){{ p.read_only ? ' - read-only' : '' }}
                </option>
            </select>
            <button
                type="button"
                class="text-dim hover:text-lava p-1"
                aria-label="Remove mapping"
                @click="remove(i)"
            >
                <Icon name="heroicons:trash" size="14" />
            </button>
        </div>
    </div>
</template>
