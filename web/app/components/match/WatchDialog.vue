<script setup lang="ts">
import type { SwipeSession } from '~/types/swipe';
import type { LobbySummary } from '~/types/together';

// What to do with the matches: a new Goon2gether room, one of my rooms, a playlist, or my Watch
// later queue. The others are told about the room and can join it from the session.
const props = defineProps<{ session: SwipeSession; sceneIds: number[]; together: boolean }>();
const emit = defineEmits<{ close: [] }>();

const perms = useMyPermissions();
const swipe = useApiSwipe();
const { listLobbies } = useApiTogether();
const { createPlaylist } = useApiPlaylists();
const { addToWatchLater } = useApiWatchLater();

const rooms = ref<LobbySummary[]>([]);
const busy = ref('');
const error = ref('');
const saved = ref<{ text: string; to: string } | null>(null);

const canRoom = computed(() => props.together && perms.has('goon2gether:use'));
const actions = computed(() =>
    [
        {
            id: 'room',
            show: canRoom.value && perms.has('goon2gether:host'),
            icon: 'heroicons:user-group',
            label: 'Watch together',
            hint: 'Opens a Goon2gether room and invites the others',
            run: () => openRoom(),
        },
        {
            id: 'playlist',
            show: perms.has('playlists:create'),
            icon: 'heroicons:queue-list',
            label: 'Save as a playlist',
            hint: 'A private playlist of these videos',
            run: savePlaylist,
        },
        {
            id: 'later',
            show: perms.has('watch_later:use'),
            icon: 'heroicons:clock',
            label: 'Add to Watch later',
            hint: 'In your own queue',
            run: saveLater,
        },
    ].filter((a) => a.show),
);

onMounted(async () => {
    if (!canRoom.value) return;
    try {
        rooms.value = ((await listLobbies()).lobbies ?? []).filter((l) => l.is_member);
    } catch {
        // a new room can still be opened
    }
});

async function run(id: string, action: () => Promise<void>) {
    if (busy.value) return;
    busy.value = id;
    error.value = '';
    try {
        await action();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Something went wrong';
    } finally {
        busy.value = '';
    }
}

async function openRoom(lobbyId?: string) {
    const res = await swipe.watchTogether(props.session.id, { sceneIds: props.sceneIds, lobbyId });
    await navigateTo(`/together/${res.lobby_id}`);
}

async function savePlaylist() {
    const p = await createPlaylist({ name: props.session.name, scene_ids: props.sceneIds });
    saved.value = { text: 'Playlist created', to: `/playlists/${p.uuid}` };
}

async function saveLater() {
    await addToWatchLater({ sceneIds: props.sceneIds });
    saved.value = { text: 'Added to Watch later', to: '/watch-later' };
}
</script>

<template>
    <MatchDialog
        visible
        :title="`${sceneIds.length} match${sceneIds.length > 1 ? 'es' : ''}`"
        @close="emit('close')"
    >
        <div class="space-y-2">
            <button
                v-for="a in actions"
                :key="a.id"
                type="button"
                class="border-border hover:border-lava/40 flex w-full items-center gap-3 rounded-lg
                    border px-3 py-2.5 text-left transition-colors disabled:opacity-50"
                :disabled="!!busy"
                @click="run(a.id, a.run)"
            >
                <Icon :name="a.icon" size="17" class="text-lava shrink-0" />
                <span class="min-w-0 flex-1">
                    <span class="block text-xs font-medium text-white">{{ a.label }}</span>
                    <span class="text-dim block text-[11px]">{{ a.hint }}</span>
                </span>
                <LoadingSpinner v-if="busy === a.id" />
            </button>
        </div>
        <template v-if="rooms.length">
            <h4 class="text-dim mt-4 mb-2 text-[10px] font-semibold tracking-wider uppercase">
                Add to one of your rooms
            </h4>
            <button
                v-for="r in rooms"
                :key="r.id"
                type="button"
                class="hover:bg-surface flex w-full items-center gap-3 rounded-md px-3 py-2
                    text-left text-xs transition-colors disabled:opacity-50"
                :disabled="!!busy"
                @click="run(r.id, () => openRoom(r.id))"
            >
                <span class="min-w-0 flex-1 truncate text-white">{{ r.name }}</span>
                <span class="text-dim text-[11px]">{{ r.online_count }} online</span>
            </button>
        </template>
        <p v-if="saved" class="text-emerald mt-3 flex items-center gap-2 text-xs" role="status">
            <Icon name="heroicons:check-circle" size="14" />
            {{ saved.text }}
            <NuxtLink :to="saved.to" class="text-white underline">Open</NuxtLink>
        </p>
        <p v-if="error" class="text-lava mt-3 text-[11px]" role="alert">{{ error }}</p>
    </MatchDialog>
</template>
