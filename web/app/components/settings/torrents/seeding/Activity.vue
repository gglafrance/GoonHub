<script setup lang="ts">
// Activity log of the rotation (every torrent), newest first, paginated.
import type { TorrentSeedingLogEntry } from '~/types/torrentSeeding';

const api = useApiTorrentSeeding();
const entries = ref<TorrentSeedingLogEntry[]>([]);
const total = ref(0);
const page = ref(0);
const pageSize = 50;
const error = ref('');

async function reload() {
    try {
        const res = await api.getLog(pageSize, page.value * pageSize);
        entries.value = res.entries;
        total.value = res.total;
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the activity';
    }
}

onMounted(reload);
watch(page, reload);
defineExpose({ reload });

const pages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));
</script>

<template>
    <div class="space-y-2">
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
        <TorrentsTabsSeedingLog :entries="entries" show-names :title="`Activity (${total})`" />
        <div v-if="pages > 1" class="flex items-center justify-end gap-2 text-[11px]">
            <button
                type="button"
                class="text-dim hover:text-white disabled:opacity-40"
                :disabled="page === 0"
                @click="page--"
            >
                Newer
            </button>
            <span class="text-dim tabular-nums">{{ page + 1 }} / {{ pages }}</span>
            <button
                type="button"
                class="text-dim hover:text-white disabled:opacity-40"
                :disabled="page + 1 >= pages"
                @click="page++"
            >
                Older
            </button>
        </div>
    </div>
</template>
