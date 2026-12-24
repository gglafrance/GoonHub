<script setup lang="ts">
// Settings > Torrents > Previews (torrents:integration, docs/TORRENTS.md "Previews"): the
// video peeks (size of the beginning and the end, frames, concurrency, timeout), the cache of
// the resized images and the extensions treated as images.
import type { TorrentPreviewSettings, TorrentPreviewSettingsUpdate } from '~/types/torrentPreview';

const api = useApiTorrentPreview();
const { formatSize } = useFormatter();

/** The extensions are typed as text. */
type Form = Omit<TorrentPreviewSettingsUpdate, 'image_extensions'> & { extensions: string };

const cacheBytes = ref(0);
function toForm(s: TorrentPreviewSettings): Form {
    cacheBytes.value = s.cache_bytes;
    return {
        peek_head_mib: s.peek_head_mib,
        peek_tail_mib: s.peek_tail_mib,
        peek_frames: s.peek_frames,
        max_concurrent_peeks: s.max_concurrent_peeks,
        peek_timeout_minutes: s.peek_timeout_minutes,
        cache_max_mib: s.cache_max_mib,
        extensions: s.image_extensions.join(', '),
    };
}
const { form, loadError } = useSettingsObject<Form>({
    load: async () => toForm(await api.getSettings()),
    save: async ({ extensions, ...value }) =>
        toForm(
            await api.updateSettings({ ...value, image_extensions: parseExtensions(extensions) }),
        ),
});

interface Field {
    key: keyof Omit<Form, 'extensions'>;
    label: string;
    unit?: string;
    hint: string;
    min: number;
    max: number;
}
const PEEKS: Field[] = [
    {
        key: 'peek_head_mib',
        label: 'Peek size',
        unit: 'MiB',
        hint: 'Downloaded from the beginning of a video.',
        min: 1,
        max: 1024,
    },
    {
        key: 'peek_tail_mib',
        label: 'End of MP4 files',
        unit: 'MiB',
        hint: 'Their index may be at the end. At most 1% of the file is awaited, 0 for never.',
        min: 0,
        max: 256,
    },
    {
        key: 'peek_frames',
        label: 'Frames per peek',
        hint: 'Extracted from the beginning.',
        min: 1,
        max: 24,
    },
    {
        key: 'max_concurrent_peeks',
        label: 'Peeks at the same time',
        hint: 'The others wait in the queue.',
        min: 1,
        max: 16,
    },
    {
        key: 'peek_timeout_minutes',
        label: 'Peek timeout',
        unit: 'min',
        hint: 'A peek without its pieces by then fails and is undone.',
        min: 1,
        max: 1440,
    },
];
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" />
    <div v-else class="space-y-9">
        <SettingsSection
            title="Video peeks"
            description="A peek downloads the beginning of a video to extract a few frames. The partial file stays on disk, out of the library, until you discard it."
        >
            <SettingsNumber
                v-for="f in PEEKS"
                :key="f.key"
                v-model="form[f.key]"
                :label="f.label"
                :hint="f.hint"
                :unit="f.unit"
                :min="f.min"
                :max="f.max"
            />
        </SettingsSection>
        <SettingsSection
            title="Images"
            description="The images of a torrent are shown before its videos are downloaded."
        >
            <SettingsNumber
                v-model="form.cache_max_mib"
                label="Image cache"
                :hint="`Resized images, the least recently used go first. ${formatSize(cacheBytes)} in use.`"
                unit="MiB"
                :min="64"
                :max="1048576"
            />
            <SettingsText
                v-model="form.extensions"
                label="Image extensions"
                hint="Separated by commas or spaces, without the dot. Video extensions are refused."
                placeholder="jpg, jpeg, png, webp"
                stack
            />
        </SettingsSection>
    </div>
</template>
