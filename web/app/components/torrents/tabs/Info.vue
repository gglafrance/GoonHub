<script setup lang="ts">
// Info tab: hashes, metadata, dates, transfer totals, paths (when allowed), and the category,
// tags and share limits (torrents:manage).
import type { TorrentDetail } from '~/types/torrents';

const props = defineProps<{ torrent: TorrentDetail }>();
const emit = defineEmits<{ changed: [] }>();

const perms = useMyPermissions();
const { formatSize } = useFormatter();
const t = computed(() => props.torrent);
const canManage = computed(() => perms.has('torrents:manage') && t.value.live);

const rows = computed(() => {
    const out: { label: string; value: string; mono?: boolean }[] = [
        { label: 'qBittorrent id', value: t.value.torrent_id, mono: true },
    ];
    if (t.value.info_hash_v1)
        out.push({ label: 'Info hash v1', value: t.value.info_hash_v1, mono: true });
    if (t.value.info_hash_v2)
        out.push({ label: 'Info hash v2', value: t.value.info_hash_v2, mono: true });
    if (t.value.comment) out.push({ label: 'Comment', value: t.value.comment });
    if (t.value.created_by) out.push({ label: 'Created by', value: t.value.created_by });
    if (t.value.piece_length)
        out.push({ label: 'Piece size', value: formatSize(t.value.piece_length) });
    const props_ = t.value.properties;
    if (props_?.pieces_num) {
        out.push({ label: 'Pieces', value: `${props_.pieces_have} / ${props_.pieces_num}` });
    }
    out.push({ label: 'Files', value: `${t.value.file_count} (${t.value.linked_count} linked)` });
    out.push({ label: 'Private', value: t.value.private ? 'Yes' : 'No' });
    if (t.value.tracker_host) out.push({ label: 'Tracker', value: t.value.tracker_host });
    if (t.value.downloaded !== undefined)
        out.push({ label: 'Downloaded', value: formatSize(t.value.downloaded) });
    if (t.value.uploaded !== undefined)
        out.push({ label: 'Uploaded', value: formatSize(t.value.uploaded) });
    out.push({ label: 'Ratio', value: formatRatio(t.value.ratio) });
    if (t.value.save_path)
        out.push({ label: 'Save path (qBittorrent)', value: t.value.save_path, mono: true });
    if (t.value.local_content_path)
        out.push({ label: 'Content (GoonHub)', value: t.value.local_content_path, mono: true });
    if (t.value.auto_tmm)
        out.push({
            label: 'Automatic management',
            value: 'On (category changes are refused: they would move files)',
        });
    return out;
});
</script>

<template>
    <div class="grid gap-4 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div class="glass-panel p-4">
            <dl class="grid grid-cols-[9rem_minmax(0,1fr)] gap-x-3 gap-y-1.5 text-xs">
                <template v-for="r in rows" :key="r.label">
                    <dt class="text-dim">{{ r.label }}</dt>
                    <dd class="break-all text-white" :class="{ 'font-mono text-[11px]': r.mono }">
                        {{ r.value }}
                    </dd>
                </template>
                <dt class="text-dim">Added</dt>
                <dd class="text-white">
                    <UiFormattedDate v-if="t.added_at" :datetime="t.added_at" time />
                    <span v-else>-</span>
                </dd>
                <dt class="text-dim">Completed</dt>
                <dd class="text-white">
                    <UiFormattedDate v-if="t.completed_at" :datetime="t.completed_at" time />
                    <span v-else>-</span>
                </dd>
                <template v-if="t.creation_date">
                    <dt class="text-dim">Created</dt>
                    <dd class="text-white"><UiFormattedDate :datetime="t.creation_date" /></dd>
                </template>
            </dl>
        </div>
        <TorrentsTabsInfoEdit v-if="canManage" :torrent="t" @changed="emit('changed')" />
    </div>
</template>
