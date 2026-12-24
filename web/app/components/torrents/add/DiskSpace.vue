<script setup lang="ts">
// Free space in the Add dialog: the space of the target storage path against the size of the
// selected files (warning, or refusal when the server refuses adds that do not fit), and the
// "most free space" automatic choice when it is turned on (Settings > Torrents > Operations).
import type { TorrentDiskStatus } from '~/types/torrentOps';
import type { TorrentAddChoice, TorrentAddEntry } from '~/utils/torrentAdd';

const props = defineProps<{ entries: TorrentAddEntry[] }>();
const choice = defineModel<TorrentAddChoice>({ required: true });

const api = useApiTorrentOps();
const { formatSize } = useFormatter();
const disk = ref<TorrentDiskStatus | null>(null);
let manualId: number | null = null;

onMounted(async () => {
    try {
        disk.value = await api.getDisk();
        // auto-pick on: start with the automatic choice
        if (disk.value.auto_pick && disk.value.suggested_storage_path_id !== null) {
            manualId = choice.value.storagePathId;
            choice.value = { ...choice.value, storagePathId: null };
        }
    } catch {
        // no permission or unavailable: nothing shown
        disk.value = null;
    }
});

const auto = computed({
    get: () => choice.value.storagePathId === null,
    set: (on: boolean) => {
        if (on) manualId = choice.value.storagePathId;
        choice.value = {
            ...choice.value,
            storagePathId: on ? null : (manualId ?? disk.value?.suggested_storage_path_id ?? null),
        };
    },
});

const target = computed(() => {
    const id = choice.value.storagePathId ?? disk.value?.suggested_storage_path_id;
    return disk.value?.paths?.find((p) => p.storage_path_id === id) ?? null;
});

// size of the selected files (undefined without files:view_size)
const needed = computed<number | undefined>(() => {
    let total = 0;
    for (const e of props.entries) {
        if (!e.include || e.item.error || e.item.already_in_client) continue;
        for (const f of e.item.files) {
            if (!e.selected.has(f.index)) continue;
            if (f.size === undefined) return undefined;
            total += f.size;
        }
    }
    return total;
});

const fits = computed(() => {
    const t = target.value;
    if (!t || t.error || needed.value === undefined) return true;
    return needed.value <= t.free - t.reserve;
});
</script>

<template>
    <div
        v-if="disk && target"
        class="mt-3 rounded-md border px-3 py-2 text-[11px]"
        :class="
            fits
                ? 'border-border text-dim'
                : disk.refuse_add
                  ? 'border-red-500/30 bg-red-500/5 text-red-400'
                  : 'border-amber-500/30 bg-amber-500/5 text-amber-400'
        "
    >
        <div class="flex flex-wrap items-center justify-between gap-2">
            <span>
                <template v-if="target.error">{{ target.name }}: {{ target.error }}</template>
                <template v-else>
                    {{ formatSize(target.free) }} free on {{ target.name }}
                    <template v-if="needed !== undefined">
                        · {{ formatSize(needed) }} selected</template
                    >
                    · reserve {{ formatSize(target.reserve) }}
                </template>
            </span>
            <label v-if="disk.auto_pick" class="flex items-center gap-1.5">
                <input v-model="auto" type="checkbox" class="accent-lava" />
                Most free space
            </label>
        </div>
        <p v-if="!fits">
            {{
                disk.refuse_add
                    ? 'Not enough free space: the add will be refused. Select fewer files or another storage path.'
                    : 'Not enough free space with the reserve: select fewer files or another storage path.'
            }}
        </p>
    </div>
</template>
