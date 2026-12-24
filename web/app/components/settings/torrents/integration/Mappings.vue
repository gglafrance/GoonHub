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
</script>

<template>
    <SettingsSection
        title="Path mappings"
        description="Where the save paths of qBittorrent are in GoonHub. The longest matching path wins."
    >
        <template #actions>
            <button type="button" class="settings-button" @click="add(storagePaths)">
                <Icon name="heroicons:plus" size="15" />
                Add mapping
            </button>
        </template>
        <p v-if="mappings.length === 0" class="text-dim px-5 py-6 text-center text-[13px]">
            No mapping: torrents cannot be added nor linked to the library.
        </p>
        <div v-for="(m, i) in mappings" :key="i" class="flex items-center gap-2 px-4 py-3 sm:px-5">
            <div class="flex min-w-0 flex-1 flex-col gap-2 sm:flex-row sm:items-center">
                <input
                    :value="m.qbit_path"
                    placeholder="/downloads"
                    class="settings-input w-full min-w-0 font-mono sm:flex-1"
                    aria-label="qBittorrent path"
                    @input="patch(i, { qbit_path: ($event.target as HTMLInputElement).value })"
                />
                <span class="text-dim flex shrink-0 max-sm:hidden">
                    <Icon name="heroicons:arrow-right" size="15" />
                </span>
                <select
                    :value="m.storage_path_id"
                    class="settings-select w-full min-w-0 sm:flex-1"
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
            </div>
            <button
                type="button"
                class="text-dim hover:text-lava shrink-0 p-2"
                aria-label="Remove mapping"
                title="Remove mapping"
                @click="remove(i)"
            >
                <Icon name="heroicons:trash" size="16" />
            </button>
        </div>
    </SettingsSection>
</template>
