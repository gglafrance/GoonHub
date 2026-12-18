<script setup lang="ts">
import type { PoolConfig } from '~/types/jobs';

const { fetchPoolConfig, updatePoolConfig } = useApi();

const loading = ref(true);
const saving = ref(false);
const error = ref('');
const message = ref('');

const metadataWorkers = ref(0);
const thumbnailWorkers = ref(0);
const spritesWorkers = ref(0);
const animatedThumbnailsWorkers = ref(0);
const fingerprintWorkers = ref(0);
const integrityWorkers = ref(1);
const duplicationEnabled = ref(false);

const loadConfig = async () => {
    loading.value = true;
    error.value = '';
    try {
        const config: PoolConfig = await fetchPoolConfig();
        metadataWorkers.value = config.metadata_workers;
        thumbnailWorkers.value = config.thumbnail_workers;
        spritesWorkers.value = config.sprites_workers;
        animatedThumbnailsWorkers.value = config.animated_thumbnails_workers;
        fingerprintWorkers.value = config.fingerprint_workers;
        integrityWorkers.value = config.integrity_workers || 1;
        duplicationEnabled.value = config.duplication_enabled;
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load pool config';
    } finally {
        loading.value = false;
    }
};

const applyConfig = async () => {
    saving.value = true;
    error.value = '';
    message.value = '';
    try {
        await updatePoolConfig({
            metadata_workers: metadataWorkers.value,
            thumbnail_workers: thumbnailWorkers.value,
            sprites_workers: spritesWorkers.value,
            animated_thumbnails_workers: animatedThumbnailsWorkers.value,
            fingerprint_workers: fingerprintWorkers.value,
            integrity_workers: integrityWorkers.value,
        });
        message.value = 'Pool configuration updated';
        setTimeout(() => {
            message.value = '';
        }, 3000);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to update pool config';
    } finally {
        saving.value = false;
    }
};

const clamp = (val: number) => Math.max(1, Math.min(10, val));

onMounted(() => {
    loadConfig();
});
</script>

<template>
    <div class="glass-panel p-5">
        <div class="mb-4">
            <h3 class="text-sm font-semibold text-white">Worker Pool Configuration</h3>
            <p class="text-dim mt-1 text-[11px]">
                Configure the number of concurrent workers for each processing phase. Changes take
                effect immediately.
            </p>
        </div>

        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava mb-4 rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>

        <div
            v-if="message"
            class="mb-4 rounded-lg border border-emerald-500/20 bg-emerald-500/5 px-3 py-2 text-xs
                text-emerald-400"
        >
            {{ message }}
        </div>

        <div v-if="loading" class="text-dim py-8 text-center text-xs">Loading...</div>

        <div v-else class="space-y-4">
            <!-- Metadata Workers -->
            <div class="flex items-center justify-between">
                <div>
                    <label class="flex items-center gap-1.5 text-xs font-medium text-white">
                        <Icon name="heroicons:document-text" size="13" class="text-dim" />
                        Metadata
                    </label>
                    <p class="text-dim text-[10px]">
                        Extracts video duration, resolution, codec info
                    </p>
                </div>
                <input
                    v-model.number="metadataWorkers"
                    type="number"
                    min="1"
                    max="10"
                    class="border-border bg-surface w-16 rounded-lg border px-2 py-1.5 text-center
                        text-xs text-white focus:border-white/20 focus:outline-none"
                    @change="metadataWorkers = clamp(metadataWorkers)"
                />
            </div>

            <!-- Thumbnail Workers -->
            <div class="flex items-center justify-between">
                <div>
                    <label class="flex items-center gap-1.5 text-xs font-medium text-white">
                        <Icon name="heroicons:photo" size="13" class="text-dim" />
                        Thumbnail
                    </label>
                    <p class="text-dim text-[10px]">
                        Scene preview images and static marker thumbnails
                    </p>
                </div>
                <input
                    v-model.number="thumbnailWorkers"
                    type="number"
                    min="1"
                    max="10"
                    class="border-border bg-surface w-16 rounded-lg border px-2 py-1.5 text-center
                        text-xs text-white focus:border-white/20 focus:outline-none"
                    @change="thumbnailWorkers = clamp(thumbnailWorkers)"
                />
            </div>

            <!-- Sprites Workers -->
            <div class="flex items-center justify-between">
                <div>
                    <label class="flex items-center gap-1.5 text-xs font-medium text-white">
                        <Icon name="heroicons:squares-2x2" size="13" class="text-dim" />
                        Sprites
                    </label>
                    <p class="text-dim text-[10px]">
                        Builds sprite sheets and VTT files for seek preview
                    </p>
                </div>
                <input
                    v-model.number="spritesWorkers"
                    type="number"
                    min="1"
                    max="10"
                    class="border-border bg-surface w-16 rounded-lg border px-2 py-1.5 text-center
                        text-xs text-white focus:border-white/20 focus:outline-none"
                    @change="spritesWorkers = clamp(spritesWorkers)"
                />
            </div>

            <!-- Animated Thumbnails Workers -->
            <div class="flex items-center justify-between">
                <div>
                    <label class="flex items-center gap-1.5 text-xs font-medium text-white">
                        <Icon name="heroicons:film" size="13" class="text-dim" />
                        Animated Thumbnails
                    </label>
                    <p class="text-dim text-[10px]">Looping video clips for marker previews</p>
                </div>
                <input
                    v-model.number="animatedThumbnailsWorkers"
                    type="number"
                    min="1"
                    max="10"
                    class="border-border bg-surface w-16 rounded-lg border px-2 py-1.5 text-center
                        text-xs text-white focus:border-white/20 focus:outline-none"
                    @change="animatedThumbnailsWorkers = clamp(animatedThumbnailsWorkers)"
                />
            </div>

            <!-- Fingerprint Workers -->
            <div v-if="duplicationEnabled" class="flex items-center justify-between">
                <div>
                    <label class="flex items-center gap-1.5 text-xs font-medium text-white">
                        <Icon name="heroicons:finger-print" size="13" class="text-dim" />
                        Fingerprint
                    </label>
                    <p class="text-dim text-[10px]">
                        Audio/visual fingerprint extraction for duplicate detection
                    </p>
                </div>
                <input
                    v-model.number="fingerprintWorkers"
                    type="number"
                    min="1"
                    max="10"
                    class="border-border bg-surface w-16 rounded-lg border px-2 py-1.5 text-center
                        text-xs text-white focus:border-white/20 focus:outline-none"
                    @change="fingerprintWorkers = clamp(fingerprintWorkers)"
                />
            </div>

            <!-- Integrity check Workers (read only checks, docs/INTEGRITY_CHECK.md) -->
            <div class="flex items-center justify-between">
                <div>
                    <label class="flex items-center gap-1.5 text-xs font-medium text-white">
                        <Icon name="heroicons:shield-check" size="13" class="text-dim" />
                        Integrity
                    </label>
                    <p class="text-dim text-[10px]">
                        Corrupt file detection (reads the files, 2 decoding threads per check)
                    </p>
                </div>
                <input
                    v-model.number="integrityWorkers"
                    type="number"
                    min="1"
                    max="10"
                    class="border-border bg-surface w-16 rounded-lg border px-2 py-1.5 text-center
                        text-xs text-white focus:border-white/20 focus:outline-none"
                    @change="integrityWorkers = clamp(integrityWorkers)"
                />
            </div>

            <!-- Apply Button -->
            <div class="border-border flex items-center justify-between border-t pt-4">
                <span class="text-dim text-[10px]">Range: 1-10 workers per pool</span>
                <button
                    :disabled="saving"
                    class="bg-lava hover:bg-lava/90 rounded-lg px-4 py-1.5 text-xs font-medium
                        text-white transition-colors disabled:opacity-50"
                    @click="applyConfig"
                >
                    {{ saving ? 'Applying...' : 'Apply' }}
                </button>
            </div>
        </div>
    </div>
</template>
