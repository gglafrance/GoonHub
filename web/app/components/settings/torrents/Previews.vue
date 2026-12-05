<script setup lang="ts">
// Settings > Torrents > Previews (torrents:integration, docs/TORRENTS.md "Previews"): the
// video peeks (size of the beginning and the end, frames, concurrency, timeout), the cache of
// the resized images and the extensions treated as images.
import type { TorrentPreviewSettings, TorrentPreviewSettingsUpdate } from '~/types/torrentPreview';

const api = useApiTorrentPreview();
const { message, error, clearMessages } = useSettingsMessage();
const { formatSize } = useFormatter();

const loading = ref(true);
const saving = ref(false);
const current = ref<TorrentPreviewSettings | null>(null);
const form = ref<TorrentPreviewSettingsUpdate>({
    peek_head_mib: 32,
    peek_tail_mib: 8,
    peek_frames: 6,
    max_concurrent_peeks: 2,
    peek_timeout_minutes: 30,
    cache_max_mib: 2048,
    image_extensions: [],
});
const extensions = ref('');

function fill(s: TorrentPreviewSettings) {
    current.value = s;
    form.value = {
        peek_head_mib: s.peek_head_mib,
        peek_tail_mib: s.peek_tail_mib,
        peek_frames: s.peek_frames,
        max_concurrent_peeks: s.max_concurrent_peeks,
        peek_timeout_minutes: s.peek_timeout_minutes,
        cache_max_mib: s.cache_max_mib,
        image_extensions: [...s.image_extensions],
    };
    extensions.value = s.image_extensions.join(', ');
}

onMounted(async () => {
    try {
        fill(await api.getSettings());
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the preview settings';
    } finally {
        loading.value = false;
    }
});

async function save() {
    clearMessages();
    saving.value = true;
    try {
        const body = { ...form.value, image_extensions: parseExtensions(extensions.value) };
        fill(await api.updateSettings(body));
        message.value = 'Preview settings saved';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the preview settings';
    } finally {
        saving.value = false;
    }
}

const fields: {
    key: keyof Omit<TorrentPreviewSettingsUpdate, 'image_extensions'>;
    label: string;
    hint: string;
    min: number;
    max: number;
}[] = [
    {
        key: 'peek_head_mib',
        label: 'Peek size (MiB)',
        hint: 'Beginning of a video downloaded by a peek',
        min: 1,
        max: 1024,
    },
    {
        key: 'peek_tail_mib',
        label: 'End of MP4 files (MiB)',
        hint: 'Their index may be at the end; at most 1% of the file is awaited (0 = never)',
        min: 0,
        max: 256,
    },
    {
        key: 'peek_frames',
        label: 'Frames per peek',
        hint: 'Extracted from the beginning',
        min: 1,
        max: 24,
    },
    {
        key: 'max_concurrent_peeks',
        label: 'Peeks at the same time',
        hint: 'The others wait in the queue',
        min: 1,
        max: 16,
    },
    {
        key: 'peek_timeout_minutes',
        label: 'Peek timeout (minutes)',
        hint: 'A peek without its pieces by then fails and is undone',
        min: 1,
        max: 1440,
    },
    {
        key: 'cache_max_mib',
        label: 'Image cache (MiB)',
        hint: 'Resized images in the data directory; the least recently used go first',
        min: 64,
        max: 1048576,
    },
];
</script>

<template>
    <div class="space-y-5">
        <div
            v-if="message"
            class="border-emerald/20 bg-emerald/5 text-emerald rounded-lg border px-3 py-2 text-xs"
        >
            {{ message }}
        </div>
        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <div v-if="loading" class="text-dim py-8 text-center text-xs">Loading...</div>
        <div v-else class="glass-panel p-5">
            <h3 class="text-sm font-semibold text-white">Previews</h3>
            <p class="text-dim mt-1 mb-4 text-xs">
                Images first and the gallery show the images of a torrent before its videos are
                downloaded; a peek downloads the beginning of a video to extract a few frames. The
                partial file stays on disk (kept out of the library) until you discard it.
            </p>
            <div class="grid gap-x-6 gap-y-3 md:grid-cols-2">
                <label v-for="f in fields" :key="f.key" class="block text-xs">
                    <span class="text-white">{{ f.label }}</span>
                    <input
                        v-model.number="form[f.key]"
                        type="number"
                        :min="f.min"
                        :max="f.max"
                        class="border-border bg-surface mt-1 w-full rounded-md border px-2 py-1.5
                            text-xs text-white"
                    />
                    <span class="text-dim mt-0.5 block text-[11px]">{{ f.hint }}</span>
                </label>
                <label class="block text-xs md:col-span-2">
                    <span class="text-white">Image extensions</span>
                    <input
                        v-model="extensions"
                        type="text"
                        class="border-border bg-surface mt-1 w-full rounded-md border px-2 py-1.5
                            text-xs text-white"
                        placeholder="jpg, jpeg, png, webp"
                    />
                    <span class="text-dim mt-0.5 block text-[11px]">
                        Separated by commas or spaces, without the dot (video extensions are
                        refused)
                    </span>
                </label>
            </div>
            <div class="mt-4 flex items-center justify-end gap-3">
                <span v-if="current" class="text-dim mr-auto text-[11px]">
                    Cache in use: {{ formatSize(current.cache_bytes) }}
                </span>
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                        text-white disabled:opacity-40"
                    :disabled="saving"
                    @click="save"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
            </div>
        </div>
    </div>
</template>
