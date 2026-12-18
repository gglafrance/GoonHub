<script setup lang="ts">
import type { PlaylistDetail } from '~/types/playlist';
import type { PlaylistQueueItem } from '~/utils/playlistQueue';

// Hero of the playlist page: the first thumbnail blurred as a backdrop, a cover mosaic, the
// name, owner, audience, item count and total duration, Play all / Shuffle / Resume, and the
// actions of hero/Actions.vue. The toolbar slot holds the view switcher.
const props = defineProps<{
    playlist: PlaylistDetail;
    items: PlaylistQueueItem[];
    isOwner: boolean;
    busy?: boolean;
    /** Resume point (the last item played and the time in its scene) */
    resume: { title: string; positionS: number } | null;
}>();

const emit = defineEmits<{
    playAll: [];
    shuffle: [];
    resume: [];
    edit: [];
    delete: [];
    toggleLike: [];
    duplicate: [];
    unpublish: [];
    collaborators: [];
}>();

defineSlots<{ toolbar?: () => unknown }>();

const { formatDuration } = useFormatter();

const visibility = computed(() => playlistVisibilityOption(props.playlist.visibility));
const sharedNames = computed(() => (props.playlist.shared_with ?? []).map((u) => u.username));
const isMarkers = computed(() => props.playlist.kind === 'markers');
// Collaborative playlists (docs/COLLABORATIVE_PLAYLISTS.md): the accepted collaborators
const collaborators = computed(() => props.playlist.collaborators ?? []);

const kindLabel = computed(() =>
    isMarkers.value
        ? 'Marker playlist'
        : props.playlist.kind === 'smart'
          ? 'Smart playlist'
          : 'Playlist',
);
const kindIcon = computed(() =>
    isMarkers.value
        ? 'heroicons:bookmark'
        : props.playlist.kind === 'smart'
          ? 'heroicons:sparkles'
          : 'heroicons:film',
);

const count = computed(() => props.items.length);
const noun = computed(() => {
    const word = isMarkers.value ? 'marker' : 'video';
    return count.value === 1 ? word : `${word}s`;
});
// Seconds of the items listed (the playlist total for the server-side counts)
const duration = computed(() => {
    const listed = props.items.reduce((sum, i) => sum + i.duration, 0);
    return listed || Number(props.playlist.total_duration) || 0;
});

const thumbnails = computed(() =>
    props.items
        .map((i) => i.thumbnailUrl)
        .filter((u): u is string => !!u)
        .slice(0, 4),
);
const backdrop = computed(() => thumbnails.value[0] ?? null);
</script>

<template>
    <section class="border-border relative mb-4 overflow-hidden rounded-2xl border">
        <!-- Backdrop: the first thumbnail, blurred -->
        <div class="pointer-events-none absolute inset-0" aria-hidden="true">
            <img
                v-if="backdrop"
                :src="backdrop"
                alt=""
                class="h-full w-full scale-125 object-cover opacity-50 blur-3xl"
            />
            <div class="from-void/30 via-void/75 to-void absolute inset-0 bg-linear-to-b" />
            <div class="from-lava/10 absolute inset-0 bg-linear-to-tr to-transparent" />
        </div>

        <div class="relative flex flex-col gap-5 p-4 sm:p-6 md:flex-row md:items-end">
            <PlaylistHeroCover
                class="md:w-80 md:shrink-0"
                :thumbnails="thumbnails"
                :count="count"
                :noun="noun"
                :icon="kindIcon"
                @play="emit('playAll')"
            />

            <div class="min-w-0 flex-1 space-y-3">
                <div>
                    <div
                        class="text-lava flex items-center gap-1.5 text-[11px] font-semibold
                            tracking-wider uppercase"
                    >
                        <Icon :name="kindIcon" size="12" />
                        {{ kindLabel }}
                    </div>
                    <h1
                        class="mt-1 text-2xl leading-tight font-semibold break-words text-white
                            sm:text-3xl"
                    >
                        {{ playlist.name }}
                    </h1>
                    <p
                        v-if="playlist.description"
                        class="mt-1.5 line-clamp-3 text-sm text-white/70"
                    >
                        {{ playlist.description }}
                    </p>
                </div>

                <!-- Owner, audience, count, duration, date -->
                <div class="flex flex-wrap items-center gap-x-3 gap-y-2 text-xs text-white/70">
                    <NuxtLink
                        :to="`/u/${encodeURIComponent(playlist.owner.username)}`"
                        class="flex items-center gap-1.5 font-medium text-white hover:underline"
                    >
                        <SocialUserAvatar
                            :username="playlist.owner.username"
                            :user-id="playlist.owner.id"
                            size="xs"
                        />
                        {{ playlist.owner.username }}
                    </NuxtLink>
                    <button
                        v-if="collaborators.length > 0"
                        type="button"
                        class="flex items-center gap-1.5 rounded-full py-0.5 pr-2 pl-0.5
                            transition-colors hover:bg-white/10"
                        :title="`Collaborative: ${collaborators.length} ${collaborators.length === 1 ? 'collaborator' : 'collaborators'}`"
                        @click="emit('collaborators')"
                    >
                        <PlaylistCollabAvatars :users="collaborators" />
                        <span
                            class="bg-lava/15 text-lava flex items-center gap-1 rounded px-1.5
                                py-0.5 text-[10px] font-semibold"
                        >
                            <Icon name="heroicons:user-group" size="10" />
                            Collaborative
                        </span>
                    </button>
                    <span
                        class="flex items-center gap-1 rounded px-1.5 py-0.5 text-[10px]
                            font-semibold"
                        :class="
                            playlist.visibility === 'private'
                                ? 'bg-amber-500/20 text-amber-400'
                                : playlist.visibility === 'public'
                                  ? 'bg-white/10 text-white/80'
                                  : 'bg-emerald-500/15 text-emerald-400'
                        "
                        :title="visibility.description"
                    >
                        <Icon :name="visibility.icon" size="10" />
                        {{ visibility.badge }}
                    </span>
                    <span class="font-mono">{{ count }} {{ noun }}</span>
                    <span v-if="isMarkers" class="text-dim font-mono">
                        from {{ playlist.scene_count }}
                        {{ playlist.scene_count === 1 ? 'scene' : 'scenes' }}
                    </span>
                    <span v-if="duration > 0" class="flex items-center gap-1 font-mono">
                        <Icon name="heroicons:clock" size="12" />
                        {{ formatDuration(duration) }}
                    </span>
                    <span class="text-dim flex items-center gap-1">
                        <Icon name="heroicons:calendar" size="12" />
                        <UiFormattedDate :datetime="playlist.created_at" />
                    </span>
                </div>

                <p v-if="isOwner && sharedNames.length" class="text-dim text-[11px]">
                    <Icon name="heroicons:user-plus" size="11" class="mr-0.5 align-[-1px]" />
                    Also shared with {{ sharedNames.join(', ') }}
                </p>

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

                <!-- Play, then the other actions -->
                <div class="flex flex-wrap items-center gap-2 pt-1">
                    <button
                        type="button"
                        :disabled="count === 0"
                        class="bg-lava hover:bg-lava-glow flex items-center gap-1.5 rounded-lg px-4
                            py-2 text-xs font-semibold text-white transition-all
                            disabled:cursor-not-allowed disabled:opacity-40"
                        @click="emit('playAll')"
                    >
                        <Icon name="heroicons:play-solid" size="14" />
                        Play all
                    </button>
                    <button
                        type="button"
                        :disabled="count === 0"
                        class="border-border bg-surface/80 text-dim hover:border-border-hover
                            hover:bg-elevated flex items-center gap-1.5 rounded-lg border px-3 py-2
                            text-xs font-medium backdrop-blur-sm transition-all hover:text-white
                            disabled:cursor-not-allowed disabled:opacity-40"
                        @click="emit('shuffle')"
                    >
                        <Icon name="heroicons:arrows-right-left" size="14" />
                        Shuffle
                    </button>
                    <button
                        v-if="resume"
                        type="button"
                        class="border-border bg-surface/80 text-dim hover:border-border-hover
                            hover:bg-elevated flex max-w-full items-center gap-1.5 rounded-lg border
                            px-3 py-2 text-xs font-medium backdrop-blur-sm transition-all
                            hover:text-white"
                        @click="emit('resume')"
                    >
                        <Icon name="heroicons:play-pause" size="14" class="shrink-0" />
                        Resume
                        <span class="max-w-32 truncate opacity-60">{{ resume.title }}</span>
                        <span class="font-mono opacity-50">
                            {{ formatDuration(Math.floor(resume.positionS)) }}
                        </span>
                    </button>
                    <span class="bg-border mx-1 hidden h-5 w-px sm:block" aria-hidden="true" />
                    <PlaylistHeroActions
                        :playlist="playlist"
                        :is-owner="isOwner"
                        :busy="busy"
                        @toggle-like="emit('toggleLike')"
                        @duplicate="emit('duplicate')"
                        @unpublish="emit('unpublish')"
                        @edit="emit('edit')"
                        @delete="emit('delete')"
                        @collaborators="emit('collaborators')"
                    />
                </div>
            </div>
        </div>

        <div
            v-if="$slots.toolbar"
            class="border-border bg-void/40 relative flex flex-wrap items-center justify-between
                gap-2 border-t px-4 py-2 backdrop-blur-sm sm:px-6"
        >
            <slot name="toolbar" />
        </div>
    </section>
</template>
