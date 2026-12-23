<script setup lang="ts">
// One trashed video of the trash list: selection, file, specs, dates and row actions.
import type { TrashedScene } from '~/types/trash';

const props = defineProps<{
    scene: TrashedScene;
    selected: boolean;
    now: number;
    busy: boolean;
}>();

const emit = defineEmits<{
    toggle: [];
    restore: [];
    delete: [];
}>();

const { formatSize, formatDuration } = useFormatter();
const { formatDateTime } = useDateFormatter();

const thumbFailed = ref(false);
const purge = computed(() => purgeCountdown(props.scene.expires_at, props.now));
const specs = computed(() =>
    [
        props.scene.duration ? formatDuration(props.scene.duration) : '',
        resolutionLabel(props.scene.height, props.scene.width),
        props.scene.video_codec,
    ].filter(Boolean),
);
</script>

<template>
    <div
        class="flex flex-wrap items-center gap-3 px-3 py-3 transition-colors sm:px-4"
        :class="selected ? 'bg-lava/5' : 'hover:bg-white/2'"
    >
        <input
            type="checkbox"
            class="accent-lava h-4 w-4 shrink-0 cursor-pointer"
            :checked="selected"
            :aria-label="`Select ${scene.title}`"
            @change="emit('toggle')"
        />

        <div class="relative h-14 w-20 shrink-0 overflow-hidden rounded bg-black sm:w-24">
            <template v-if="scene.thumbnail_path && !thumbFailed">
                <img
                    loading="lazy"
                    :src="`/thumbnails/${scene.id}`"
                    class="absolute inset-0 h-full w-full scale-110 object-cover blur-md"
                    alt=""
                    aria-hidden="true"
                />
                <img
                    loading="lazy"
                    :src="`/thumbnails/${scene.id}`"
                    :alt="scene.title"
                    class="absolute inset-0 h-full w-full object-contain"
                    @error="thumbFailed = true"
                />
            </template>
            <div v-else class="flex h-full items-center justify-center">
                <Icon name="heroicons:film" size="20" class="text-dim/50" />
            </div>
        </div>

        <div class="min-w-0 flex-1 basis-40">
            <div class="flex flex-wrap items-center gap-x-1.5 gap-y-1">
                <h4 class="max-w-full truncate text-sm font-medium text-white" :title="scene.title">
                    {{ scene.title || `Scene #${scene.id}` }}
                </h4>
                <span
                    v-if="scene.source === 'duplicates'"
                    class="shrink-0 rounded-full border border-white/10 bg-white/5 px-1.5 text-xs
                        text-white/70"
                    :title="`Not kept when duplicate group #${scene.duplicate_group_id} was resolved`"
                >
                    Duplicate
                </span>
                <span
                    v-if="scene.kept_on_disk"
                    class="border-emerald/30 bg-emerald/10 text-emerald shrink-0 rounded-full border
                        px-1.5 text-xs"
                    title="Read-only storage path: a permanent deletion keeps the file on disk"
                >
                    Kept on disk
                </span>
                <span
                    v-if="scene.file_missing"
                    class="shrink-0 rounded-full border border-amber-500/30 bg-amber-500/10 px-1.5
                        text-xs text-amber-500"
                    title="The last missing-file check did not find this file"
                >
                    File missing
                </span>
            </div>
            <p class="text-dim mt-0.5 truncate font-mono text-xs" :title="scene.stored_path">
                <span v-if="scene.storage_path_name" class="text-white/60">
                    {{ scene.storage_path_name }}:
                </span>
                {{ scene.relative_path }}
            </p>
            <p class="text-dim mt-0.5 flex flex-wrap items-center gap-x-2 text-[13px]">
                <span class="font-medium text-white/80">{{
                    scene.size ? formatSize(scene.size) : 'Unknown size'
                }}</span>
                <span v-for="spec in specs" :key="spec">{{ spec }}</span>
                <span>Trashed <UiFormattedDate :datetime="scene.trashed_at" time /></span>
            </p>
        </div>

        <div
            class="shrink-0 rounded-full border px-2 py-0.5 text-xs font-medium max-sm:ml-7"
            :class="
                purge.soon
                    ? 'border-amber-500/30 bg-amber-500/15 text-amber-500'
                    : 'bg-surface/50 text-dim border-border/50'
            "
            :title="`Purged on ${formatDateTime(scene.expires_at)}${
                scene.scheduled_deletion_at ? ' (scheduled duplicate deletion)' : ''
            }`"
        >
            {{ purge.label }}
        </div>

        <div class="flex shrink-0 gap-1 max-sm:ml-auto">
            <button
                class="text-dim hover:text-emerald flex h-8 w-8 items-center justify-center
                    rounded-md transition-colors hover:bg-white/5 disabled:opacity-40"
                title="Restore"
                aria-label="Restore"
                :disabled="busy"
                @click="emit('restore')"
            >
                <Icon name="heroicons:arrow-uturn-left" size="16" />
            </button>
            <button
                class="text-dim hover:text-lava flex h-8 w-8 items-center justify-center rounded-md
                    transition-colors hover:bg-white/5 disabled:opacity-40"
                title="Delete permanently"
                aria-label="Delete permanently"
                :disabled="busy"
                @click="emit('delete')"
            >
                <Icon name="heroicons:trash" size="16" />
            </button>
        </div>
    </div>
</template>
