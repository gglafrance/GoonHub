<script setup lang="ts">
import type { TranscodeCacheStats } from '~/types/admin';

// Size of the cache of on-the-fly conversions, with a button to clear it.
const { getTranscodeCache, clearTranscodeCache } = useApiAdmin();
const { formatSize } = useFormatter();
const { message, error, setMessage, setError } = useSettingsMessage();

const stats = ref<TranscodeCacheStats | null>(null);
const loading = ref(false);
const showConfirm = ref(false);
const clearing = ref(false);

const usedPercent = computed(() => {
    const s = stats.value;
    if (!s || s.max_size_bytes <= 0) return 0;
    return Math.min(100, Math.round((s.size_bytes / s.max_size_bytes) * 100));
});

const maxAgeLabel = computed(() => {
    const seconds = stats.value?.max_age_seconds ?? 0;
    if (seconds >= 86400 && seconds % 86400 === 0) return plural(seconds / 86400, 'day');
    if (seconds >= 3600) return `${Math.round(seconds / 3600)} h`;
    return `${Math.round(seconds / 60)} min`;
});

const load = async () => {
    loading.value = true;
    try {
        stats.value = await getTranscodeCache();
    } catch (e) {
        setError(e, 'Failed to load the transcode cache');
    } finally {
        loading.value = false;
    }
};

const clear = async () => {
    clearing.value = true;
    try {
        const res = await clearTranscodeCache();
        stats.value = res;
        setMessage(
            `Removed ${res.removed} conversion${res.removed === 1 ? '' : 's'} (${formatSize(res.removed_bytes)})`,
        );
        showConfirm.value = false;
    } catch (e) {
        setError(e, 'Failed to clear the transcode cache');
    } finally {
        clearing.value = false;
    }
};

onMounted(load);
</script>

<template>
    <SettingsSection
        title="Conversion cache"
        description="Converted videos are kept so that playing them again or seeking back is instant. The oldest go first when it is full."
    >
        <template #actions>
            <button
                type="button"
                class="settings-button"
                :disabled="loading"
                aria-label="Refresh"
                title="Refresh"
                @click="load"
            >
                <Icon name="heroicons:arrow-path" size="15" :class="{ 'animate-spin': loading }" />
            </button>
        </template>

        <p v-if="stats && !stats.enabled" class="text-dim px-5 py-4 text-[13px]">
            Turned off in the server configuration (<code class="text-white"
                >streaming.transcode.cache.enabled</code
            >).
        </p>
        <template v-else-if="stats">
            <div class="space-y-2.5 px-4 py-4 sm:px-5">
                <div class="flex flex-wrap items-baseline justify-between gap-x-4 text-sm">
                    <span class="font-medium text-white">
                        {{ formatSize(stats.size_bytes) }}
                        <span class="text-dim font-normal">
                            of {{ formatSize(stats.max_size_bytes) }}
                        </span>
                    </span>
                    <span class="text-dim text-[13px]">
                        {{ stats.entries.toLocaleString() }}
                        conversion{{ stats.entries === 1 ? '' : 's'
                        }}<template v-if="stats.in_progress"
                            >, {{ stats.in_progress }} running</template
                        >, kept {{ maxAgeLabel }}
                    </span>
                </div>
                <div class="h-1.5 overflow-hidden rounded-full bg-white/8">
                    <div
                        class="bg-lava h-full rounded-full transition-all"
                        :style="{ width: `${usedPercent}%` }"
                    />
                </div>
            </div>
            <SettingsRow
                label="Clear the conversion cache"
                hint="The original videos are not touched."
            >
                <button
                    type="button"
                    class="settings-button-danger"
                    :disabled="stats.entries === 0"
                    @click="showConfirm = true"
                >
                    Clear
                </button>
            </SettingsRow>
        </template>
        <p v-if="message" role="status" class="text-emerald px-5 py-3 text-[13px]">{{ message }}</p>
        <p v-if="error" role="alert" class="text-lava px-5 py-3 text-[13px]">{{ error }}</p>

        <SettingsAppTranscodeCacheClearModal
            :visible="showConfirm"
            :count="stats?.entries ?? 0"
            :size="formatSize(stats?.size_bytes ?? 0)"
            :loading="clearing"
            @close="showConfirm = false"
            @confirm="clear"
        />
    </SettingsSection>
</template>
