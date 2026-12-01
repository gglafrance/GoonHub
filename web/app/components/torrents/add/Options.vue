<script setup lang="ts">
// Where and how the torrents of the Add dialog are added: storage path (mapped ones only),
// category, tags and start mode (built-in and registered by the features).
import type { TorrentAddOptions } from '~/types/torrents';
import type { TorrentAddChoice } from '~/utils/torrentAdd';

defineProps<{ options: TorrentAddOptions }>();
const choice = defineModel<TorrentAddChoice>({ required: true });

function patch(p: Partial<TorrentAddChoice>) {
    choice.value = { ...choice.value, ...p };
}

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2 py-1 text-xs text-white outline-none';
</script>

<template>
    <div class="border-border mt-4 grid gap-3 border-t pt-4 md:grid-cols-2">
        <label class="text-dim text-[11px]">
            Save to
            <select
                :value="choice.storagePathId ?? ''"
                :class="input"
                @change="
                    patch({
                        storagePathId: Number(($event.target as HTMLSelectElement).value) || null,
                    })
                "
            >
                <option v-if="options.storage_paths.length === 0" value="">
                    No mapped storage path (Settings > Torrents)
                </option>
                <!-- set by the disk space auto-pick (components/torrents/add/DiskSpace.vue) -->
                <option
                    v-if="choice.storagePathId === null && options.storage_paths.length"
                    value=""
                >
                    Most free space (automatic)
                </option>
                <option
                    v-for="p in options.storage_paths"
                    :key="p.id"
                    :value="p.id"
                    :disabled="p.read_only"
                >
                    {{ p.name }}{{ p.qbit_path ? ` (${p.qbit_path})` : ''
                    }}{{ p.read_only ? ' - read-only' : '' }}
                </option>
            </select>
        </label>
        <label class="text-dim text-[11px]">
            Category
            <select
                :value="choice.category"
                :class="input"
                @change="patch({ category: ($event.target as HTMLSelectElement).value })"
            >
                <option value="">No category</option>
                <option v-for="c in options.categories" :key="c.name" :value="c.name">
                    {{ c.name }}
                </option>
            </select>
        </label>
        <label class="text-dim text-[11px]">
            Tags (comma separated)
            <input
                :value="choice.tags"
                list="torrent-add-tags"
                :class="input"
                @input="patch({ tags: ($event.target as HTMLInputElement).value })"
            />
            <datalist id="torrent-add-tags">
                <option v-for="t in options.tags" :key="t" :value="t" />
            </datalist>
        </label>
        <fieldset class="text-dim text-[11px] md:row-span-2">
            <legend class="mb-1">Start</legend>
            <label
                v-for="m in options.modes"
                :key="m.id"
                class="hover:bg-panel/60 flex cursor-pointer items-start gap-2 rounded-md p-1.5"
            >
                <input
                    type="radio"
                    name="torrent-add-mode"
                    class="accent-lava mt-0.5"
                    :checked="choice.mode === m.id"
                    @change="patch({ mode: m.id })"
                />
                <span>
                    <span class="block text-xs text-white">{{ m.label }}</span>
                    <span class="block">{{ m.description }}</span>
                </span>
            </label>
            <p v-if="!MAGNET_MODES.has(choice.mode)" class="mt-1">
                Magnet links are started normally with this mode.
            </p>
        </fieldset>
    </div>
</template>
