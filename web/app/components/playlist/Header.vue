<script setup lang="ts">
import type { PlaylistDetail } from '~/types/playlist';

const props = defineProps<{
    playlist: PlaylistDetail;
    isOwner: boolean;
}>();

const emit = defineEmits<{
    edit: [];
    delete: [];
    toggleLike: [];
    duplicate: [];
    unpublish: [];
}>();

const { formatDuration } = useFormatter();
const perms = useMyPermissions();

// Sharing actions (docs/PLAYLISTS.md), each behind its permission
const visibility = computed(() => playlistVisibilityOption(props.playlist.visibility));
const canLike = computed(() => perms.has('playlists:like'));
const canDuplicate = computed(
    () => perms.has('playlists:duplicate') && perms.has('playlists:create'),
);
const canUnpublish = computed(
    () =>
        !props.isOwner && props.playlist.visibility === 'public' && perms.has('playlists:moderate'),
);
const sharedNames = computed(() => (props.playlist.shared_with ?? []).map((u) => u.username));
</script>

<template>
    <div class="mb-6 space-y-4">
        <!-- Title & actions -->
        <div class="flex items-start justify-between gap-4">
            <div class="min-w-0 flex-1">
                <div class="flex items-center gap-2">
                    <h1 class="truncate text-lg font-semibold text-white sm:text-xl">
                        {{ playlist.name }}
                    </h1>
                    <span
                        v-if="playlist.kind === 'markers'"
                        class="bg-lava/15 text-lava flex shrink-0 items-center gap-1 rounded px-1.5
                            py-0.5 text-[10px] font-semibold"
                    >
                        <Icon name="heroicons:bookmark" size="10" />
                        Markers
                    </span>
                    <span
                        v-else-if="playlist.kind === 'smart'"
                        class="bg-lava/15 text-lava flex shrink-0 items-center gap-1 rounded px-1.5
                            py-0.5 text-[10px] font-semibold"
                        title="Smart playlist: its videos come from search rules"
                    >
                        <Icon name="heroicons:sparkles" size="10" />
                        Smart
                    </span>
                    <span
                        class="flex shrink-0 items-center gap-1 rounded px-1.5 py-0.5 text-[10px]
                            font-semibold"
                        :class="
                            playlist.visibility === 'private'
                                ? 'bg-amber-500/20 text-amber-400'
                                : playlist.visibility === 'public'
                                  ? 'bg-white/5 text-white/70'
                                  : 'bg-emerald-500/15 text-emerald-400'
                        "
                        :title="visibility.description"
                    >
                        <Icon :name="visibility.icon" size="10" />
                        {{ visibility.badge }}
                    </span>
                </div>
                <p v-if="playlist.description" class="text-dim mt-1 text-sm">
                    {{ playlist.description }}
                </p>
                <p v-if="isOwner && sharedNames.length" class="text-dim mt-1 text-[11px]">
                    <Icon name="heroicons:user-plus" size="11" class="mr-0.5 align-[-1px]" />
                    Also shared with {{ sharedNames.join(', ') }}
                </p>
            </div>

            <div class="flex shrink-0 flex-wrap items-center justify-end gap-2">
                <button
                    class="border-border bg-surface hover:bg-elevated flex items-center gap-1.5
                        rounded-lg border px-3 py-1.5 text-xs transition-all
                        disabled:cursor-default"
                    :class="playlist.is_liked ? 'text-pink-400' : 'text-dim hover:text-pink-400'"
                    :disabled="!canLike"
                    :title="
                        canLike
                            ? playlist.is_liked
                                ? 'Remove from your liked playlists'
                                : 'Like: add to your liked playlists'
                            : 'Likes'
                    "
                    @click="emit('toggleLike')"
                >
                    <Icon
                        :name="playlist.is_liked ? 'heroicons:heart-solid' : 'heroicons:heart'"
                        size="14"
                    />
                    {{ playlist.like_count }}
                </button>

                <button
                    v-if="canDuplicate"
                    class="border-border bg-surface text-dim hover:border-border-hover
                        hover:bg-elevated flex items-center gap-1.5 rounded-lg border px-3 py-1.5
                        text-xs transition-all hover:text-white"
                    title="Make a private copy of this playlist"
                    @click="emit('duplicate')"
                >
                    <Icon name="heroicons:document-duplicate" size="14" />
                    Duplicate
                </button>
                <button
                    v-if="canUnpublish"
                    class="border-border bg-surface text-dim hover:border-lava/30 hover:text-lava
                        flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs
                        transition-all"
                    title="Take it off the Public tab: it becomes private to its owner"
                    @click="emit('unpublish')"
                >
                    <Icon name="heroicons:eye-slash" size="14" />
                    Unpublish
                </button>
                <template v-if="isOwner">
                    <button
                        class="border-border bg-surface text-dim hover:border-border-hover
                            hover:bg-elevated flex items-center gap-1.5 rounded-lg border px-3
                            py-1.5 text-xs transition-all hover:text-white"
                        @click="emit('edit')"
                    >
                        <Icon name="heroicons:pencil-square" size="14" />
                        Edit
                    </button>
                    <button
                        class="border-border bg-surface text-dim hover:border-lava/30
                            hover:text-lava flex items-center gap-1.5 rounded-lg border px-3 py-1.5
                            text-xs transition-all"
                        @click="emit('delete')"
                    >
                        <Icon name="heroicons:trash" size="14" />
                    </button>
                </template>
            </div>
        </div>

        <!-- Stats bar -->
        <div class="text-dim flex flex-wrap items-center gap-x-4 gap-y-1 text-xs">
            <span v-if="playlist.kind === 'markers'" class="flex items-center gap-1">
                <Icon name="heroicons:bookmark" size="14" />
                {{ playlist.marker_count }}
                {{ playlist.marker_count === 1 ? 'marker' : 'markers' }}
                <span class="opacity-60">
                    from {{ playlist.scene_count }}
                    {{ playlist.scene_count === 1 ? 'scene' : 'scenes' }}
                </span>
            </span>
            <span v-else class="flex items-center gap-1">
                <Icon name="heroicons:film" size="14" />
                {{ playlist.scene_count }} {{ playlist.scene_count === 1 ? 'scene' : 'scenes' }}
            </span>
            <span class="flex items-center gap-1">
                <Icon name="heroicons:clock" size="14" />
                {{ formatDuration(Number(playlist.total_duration)) }}
            </span>
            <span class="flex items-center gap-1">
                <Icon name="heroicons:user" size="14" />
                {{ playlist.owner.username }}
            </span>
            <UiFormattedDate :datetime="playlist.created_at" class="text-dim" />
        </div>

        <!-- Tags -->
        <div v-if="playlist.tags.length > 0" class="flex flex-wrap gap-1.5">
            <span
                v-for="tag in playlist.tags"
                :key="tag.id"
                class="rounded-md px-2 py-0.5 text-[11px] font-medium"
                :style="{ backgroundColor: tag.color + '20', color: tag.color }"
            >
                {{ tag.name }}
            </span>
        </div>
    </div>
</template>
