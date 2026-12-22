<script setup lang="ts">
import type { PmvTrack } from '~/types/pmv';

// Uploads a music: the server checks it, keeps its own copy and finds the beats.
const emit = defineEmits<{ uploaded: [track: PmvTrack] }>();

const pmv = usePmvStore();
const perms = useMyPermissions();
const { uploadTrack } = useApiPmv();

const input = ref<HTMLInputElement | null>(null);
/** null: nothing going on; 100: sent, being analysed */
const progress = ref<number | null>(null);
const error = ref('');
const over = ref(false);

const limits = computed(() => {
    const c = pmv.config;
    if (!c) return '';
    const used = c.max_storage_mb_per_user
        ? `, ${formatPmvBytes(c.storage_bytes)} of ${c.max_storage_mb_per_user} MB used`
        : '';
    return `Up to ${c.max_track_mb} MB and ${c.max_track_minutes} min${used}`;
});

const send = async (file: File | undefined) => {
    if (!file || progress.value !== null) return;
    error.value = '';
    const max = pmv.config?.max_track_mb;
    if (max && file.size > max * 1024 * 1024) {
        error.value = `This file is larger than ${max} MB.`;
        return;
    }
    progress.value = 0;
    try {
        const track = await uploadTrack(file, (p) => (progress.value = p));
        void pmv.refresh();
        emit('uploaded', track);
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        progress.value = null;
        if (input.value) input.value.value = '';
    }
};
const onDrop = (e: DragEvent) => {
    over.value = false;
    void send(e.dataTransfer?.files[0]);
};
</script>

<template>
    <div v-if="perms.has('pmv:upload_music')" class="space-y-2">
        <button
            type="button"
            class="border-border hover:border-lava/40 flex w-full flex-col items-center gap-1
                rounded-xl border border-dashed p-5 text-center transition-colors"
            :class="{ 'border-lava bg-lava/5': over }"
            :disabled="progress !== null"
            @click="input?.click()"
            @dragover.prevent="over = true"
            @dragleave="over = false"
            @drop.prevent="onDrop"
        >
            <template v-if="progress === null">
                <Icon name="heroicons:arrow-up-tray" size="20" class="text-lava" />
                <span class="text-sm font-medium text-white">Upload a music</span>
                <span class="text-dim text-[11px]">
                    MP3, M4A, FLAC, OGG, WAV... {{ limits }}. Only you can use it.
                </span>
            </template>
            <template v-else>
                <LoadingSpinner size="sm" />
                <span class="text-xs text-white">
                    {{ progress < 100 ? `Uploading, ${progress}%` : 'Looking for the beats...' }}
                </span>
                <span class="bg-border mt-1 h-1 w-48 overflow-hidden rounded-full">
                    <span class="bg-lava block h-full" :style="{ width: `${progress}%` }" />
                </span>
            </template>
        </button>
        <input
            ref="input"
            type="file"
            accept="audio/*,.mp3,.m4a,.aac,.flac,.ogg,.opus,.wav"
            class="hidden"
            @change="send(($event.target as HTMLInputElement).files?.[0])"
        />
        <UiErrorAlert v-if="error" :message="error" />
    </div>
    <p v-else class="text-dim text-xs">You are not allowed to upload a music.</p>
</template>
