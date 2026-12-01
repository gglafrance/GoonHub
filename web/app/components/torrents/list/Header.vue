<script setup lang="ts">
// Title of the torrent pages with the global transfer state and the Add button.
defineProps<{ canAdd: boolean }>();
const emit = defineEmits<{ add: [] }>();

const store = useTorrentsStore();
const { formatSize } = useFormatter();
const t = computed(() => store.transfer);
</script>

<template>
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div>
            <h1 class="flex items-center gap-2 text-lg font-bold text-white">
                Torrents
                <span
                    v-if="store.status"
                    class="h-2 w-2 rounded-full"
                    :class="store.status.connected ? 'bg-emerald' : 'bg-lava'"
                    :title="
                        store.status.connected ? 'Connected to qBittorrent' : store.status.error
                    "
                />
            </h1>
            <p v-if="t" class="text-dim mt-1 flex flex-wrap gap-x-3 text-xs tabular-nums">
                <span>
                    <Icon name="heroicons:arrow-down" size="11" />
                    {{ formatSpeed(t.dl_speed) || '0 B/s' }}
                </span>
                <span>
                    <Icon name="heroicons:arrow-up" size="11" />
                    {{ formatSpeed(t.up_speed) || '0 B/s' }}
                </span>
                <span v-if="t.alt_speed" class="text-amber-400">Alternative speed limits</span>
                <span v-if="t.free_space > 0">{{ formatSize(t.free_space) }} free</span>
                <span>{{ store.torrents.length }} torrents</span>
            </p>
            <p
                v-if="store.status && store.status.enabled && !store.status.connected"
                class="text-lava mt-1 text-xs"
            >
                {{ store.status.error || 'qBittorrent is unreachable' }}
            </p>
        </div>
        <button
            v-if="canAdd"
            type="button"
            class="bg-lava hover:bg-lava-glow flex items-center gap-1.5 rounded-lg px-3 py-1.5
                text-xs font-semibold text-white transition-all"
            @click="emit('add')"
        >
            <Icon name="heroicons:plus" size="14" />
            Add
        </button>
    </div>
</template>
