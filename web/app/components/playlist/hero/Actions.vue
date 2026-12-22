<script setup lang="ts">
import type { PlaylistDetail } from '~/types/playlist';
import type { MosaicSource } from '~/utils/mosaic';

// Secondary actions of the playlist hero (docs/PLAYLISTS.md), each behind its permission: like,
// send to friends, duplicate, unpublish (moderators), collaborators
// (docs/COLLABORATIVE_PLAYLISTS.md), edit (owner and managers) and delete (owner).
const props = defineProps<{
    playlist: PlaylistDetail;
    isOwner: boolean;
    busy?: boolean;
}>();

const emit = defineEmits<{
    toggleLike: [];
    duplicate: [];
    unpublish: [];
    edit: [];
    delete: [];
    collaborators: [];
}>();

const perms = useMyPermissions();
const canLike = computed(() => perms.has('playlists:like'));
const canDuplicate = computed(
    () => perms.has('playlists:duplicate') && perms.has('playlists:create'),
);
const canUnpublish = computed(
    () =>
        !props.isOwner && props.playlist.visibility === 'public' && perms.has('playlists:moderate'),
);
// Send to friends: someone else's playlist the user sees, or their own once shared with
// someone (each recipient's card says "private" when they are not in its audience)
const canSend = computed(
    () =>
        !props.isOwner ||
        props.playlist.visibility !== 'private' ||
        (props.playlist.shared_with?.length ?? 0) > 0,
);

// Open in mosaic (docs/MOSAIC.md): the first items play at once. Markers are opened as ranges
// of their scene, so that the markers of other users the playlist shows play as well.
const mosaicSources = computed<MosaicSource[]>(() =>
    props.playlist.kind === 'markers'
        ? props.playlist.markers.slice(0, MOSAIC_MAX_TILES).map((m) => {
              const r = markerPlayRange(
                  m.marker.timestamp,
                  m.marker.end_timestamp,
                  m.scene.duration,
                  props.playlist.marker_default_duration || undefined,
              );
              return { kind: 'range', sceneId: m.scene.id, start: r.start, end: r.end };
          })
        : sceneSources(props.playlist.scenes.slice(0, MOSAIC_MAX_TILES).map((s) => s.scene.id)),
);
const access = computed(() => props.playlist.access);
// Edit: the owner, or a manager (name, description, tags)
const canEdit = computed(() => props.isOwner || access.value?.my_role === 'manager');
// The collaborators dialog: who may invite, and every member of a collaborative playlist
const showCollaborators = computed(
    () =>
        !!access.value?.can_invite ||
        (!!access.value?.my_role && (props.playlist.collaborators?.length ?? 0) > 0),
);

const buttonClass = `border-border bg-surface/80 text-dim hover:border-border-hover hover:bg-elevated
    flex items-center gap-1.5 rounded-lg border px-3 py-2 text-xs backdrop-blur-sm transition-all
    hover:text-white disabled:cursor-not-allowed disabled:opacity-50`;
</script>

<template>
    <div class="flex flex-wrap items-center gap-2">
        <button
            type="button"
            :class="[
                buttonClass,
                playlist.is_liked ? 'text-pink-400 hover:text-pink-300' : 'hover:text-pink-400',
            ]"
            :disabled="!canLike"
            :aria-pressed="playlist.is_liked"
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

        <MosaicOpenButton :sources="mosaicSources" :button-class="buttonClass" compact-label />
        <PmvMakeButton
            :source="{ kind: 'playlist', playlist_uuid: playlist.uuid, name: playlist.name }"
            :button-class="buttonClass"
            compact-label
        />

        <ShareButton
            v-if="canSend"
            :subject="{ kind: 'playlist', uuid: playlist.uuid, name: playlist.name }"
            label="Send to friends"
        />

        <button
            v-if="canDuplicate"
            type="button"
            :class="buttonClass"
            :disabled="busy"
            title="Make a private copy of this playlist"
            aria-label="Duplicate"
            @click="emit('duplicate')"
        >
            <Icon name="heroicons:document-duplicate" size="14" />
            <span class="hidden sm:inline">Duplicate</span>
        </button>
        <button
            v-if="canUnpublish"
            type="button"
            :class="[buttonClass, 'hover:border-lava/30 hover:text-lava']"
            :disabled="busy"
            title="Take it off the Public tab: it becomes private to its owner"
            @click="emit('unpublish')"
        >
            <Icon name="heroicons:eye-slash" size="14" />
            Unpublish
        </button>
        <button
            v-if="showCollaborators"
            type="button"
            :class="buttonClass"
            title="Collaborators: who can edit this playlist"
            aria-label="Collaborators"
            @click="emit('collaborators')"
        >
            <Icon name="heroicons:user-plus" size="14" />
            <span class="hidden sm:inline">
                {{ access?.can_invite ? 'Collaborators' : 'Members' }}
            </span>
        </button>
        <button
            v-if="canEdit"
            type="button"
            :class="buttonClass"
            aria-label="Edit the playlist"
            @click="emit('edit')"
        >
            <Icon name="heroicons:pencil-square" size="14" />
            <span class="hidden sm:inline">Edit</span>
        </button>
        <template v-if="isOwner">
            <button
                type="button"
                :class="[buttonClass, 'hover:border-lava/30 hover:text-lava']"
                title="Delete the playlist"
                aria-label="Delete the playlist"
                @click="emit('delete')"
            >
                <Icon name="heroicons:trash" size="14" />
            </button>
        </template>
    </div>
</template>
