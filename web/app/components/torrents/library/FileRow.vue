<script setup lang="ts">
// One file of the Library tab: path, size, progress, link badge, linked scene (copy, trashed
// markers) and the per-file actions (torrents:link). Two lines, so it stays readable on a phone.
import type { TorrentLibraryFile, TorrentLinkLevel } from '~/types/torrentLink';

const props = defineProps<{
    file: TorrentLibraryFile;
    selectable: boolean;
    selected: boolean;
    canLink: boolean;
    canVerify: boolean;
    busy: boolean;
}>();

const emit = defineEmits<{
    toggle: [];
    verify: [level: TorrentLinkLevel];
    unlink: [];
    link: [];
}>();

const { formatSize } = useFormatter();
const linked = computed(() => props.file.scene_id !== null);
const name = computed(() => props.file.path.split('/').pop() ?? props.file.path);
const folder = computed(() => {
    const i = props.file.path.lastIndexOf('/');
    return i > 0 ? props.file.path.slice(0, i) : '';
});
const pct = computed(() => Math.floor(props.file.progress * 1000) / 10);

const iconBtn =
    'text-dim hover:text-white flex h-6 w-6 items-center justify-center rounded-md hover:bg-white/5 disabled:opacity-30';
</script>

<template>
    <div class="flex items-start gap-2 px-2.5 py-2 text-xs" :class="selected ? 'bg-lava/5' : ''">
        <input
            v-if="selectable"
            type="checkbox"
            class="accent-lava mt-0.5 h-3.5 w-3.5 shrink-0"
            :checked="selected"
            :aria-label="`Select ${name}`"
            @change="emit('toggle')"
        />
        <div class="min-w-0 flex-1">
            <p class="truncate" :title="file.path">
                <span v-if="folder" class="text-dim">{{ folder }}/</span>
                <span :class="file.priority === 0 ? 'text-dim' : 'text-fg'">{{ name }}</span>
            </p>
            <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[10px]">
                <TorrentsLinkBadge
                    v-if="linked"
                    :method="file.link_method"
                    :level="file.link_level"
                />
                <span
                    v-else
                    class="text-dim"
                    :title="file.checked_at ? 'Checked by a deep search' : ''"
                >
                    Not linked<template v-if="file.checked_at">
                        (deep checked <NuxtTime :datetime="file.checked_at" relative />)</template
                    >
                </span>
                <NuxtLink
                    v-if="linked"
                    :to="`/watch/${file.scene_id}`"
                    class="text-lava max-w-full truncate hover:underline sm:max-w-xs"
                    :title="file.linked_path || file.scene_title"
                >
                    {{ file.scene_title || `Scene #${file.scene_id}` }}
                </NuxtLink>
                <span
                    v-if="linked && file.is_copy"
                    class="rounded border border-white/10 px-1 text-amber-400"
                    title="Linked to a copy of the scene, not its main file"
                >
                    Copy
                </span>
                <span
                    v-if="file.scene_trashed"
                    class="border-lava/30 text-lava rounded border px-1"
                    title="The scene is in the trash"
                >
                    Trashed
                </span>
                <span v-if="file.size !== undefined" class="text-dim tabular-nums">
                    {{ formatSize(file.size) }}
                </span>
                <span
                    class="tabular-nums"
                    :class="file.progress >= 1 ? 'text-emerald' : 'text-dim'"
                >
                    {{ pct }}%
                </span>
                <span v-if="file.priority === 0" class="text-dim">skipped</span>
            </div>
        </div>
        <div v-if="canLink" class="flex shrink-0 items-center gap-0.5">
            <template v-if="linked">
                <button
                    type="button"
                    :class="iconBtn"
                    :disabled="busy || !canVerify"
                    title="Verify sampled pieces"
                    aria-label="Verify sampled pieces"
                    @click="emit('verify', 'sampled')"
                >
                    <Icon name="heroicons:magnifying-glass-circle" size="14" />
                </button>
                <button
                    type="button"
                    :class="iconBtn"
                    :disabled="busy || !canVerify"
                    title="Verify every piece"
                    aria-label="Verify every piece"
                    @click="emit('verify', 'full')"
                >
                    <Icon name="heroicons:shield-check" size="14" />
                </button>
                <button
                    type="button"
                    :class="iconBtn"
                    :disabled="busy"
                    title="Unlink (no file is touched)"
                    aria-label="Unlink"
                    @click="emit('unlink')"
                >
                    <Icon name="heroicons:link-slash" size="14" />
                </button>
            </template>
            <button
                type="button"
                :class="iconBtn"
                :disabled="busy"
                :title="linked ? 'Link to another scene' : 'Link to a scene by hand'"
                :aria-label="linked ? 'Link to another scene' : 'Link to a scene by hand'"
                @click="emit('link')"
            >
                <Icon name="heroicons:link" size="14" />
            </button>
        </div>
    </div>
</template>
