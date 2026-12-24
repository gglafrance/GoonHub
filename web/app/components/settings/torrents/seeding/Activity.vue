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
    <SettingsSection title="Activity" :description="`${total} entries, newest first.`" plain>
        <template v-if="pages > 1" #actions>
            <button type="button" class="settings-button" :disabled="page === 0" @click="page--">
                Newer
            </button>
            <span class="text-dim text-[13px] tabular-nums">{{ page + 1 }} / {{ pages }}</span>
            <button
                type="button"
                class="settings-button"
                :disabled="page + 1 >= pages"
                @click="page++"
            >
                Older
            </button>
        </template>
        <SettingsNotice v-if="error" tone="error" :message="error" />
        <TorrentsTabsSeedingLog v-else :entries="entries" show-names title="Log" />
    </SettingsSection>
</template>
