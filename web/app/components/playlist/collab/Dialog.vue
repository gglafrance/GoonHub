<script setup lang="ts">
import type {
    PlaylistCollaborator,
    PlaylistCollaboratorRole,
    PlaylistDetail,
} from '~/types/playlist';

// Collaborators dialog of a playlist (docs/COLLABORATIVE_PLAYLISTS.md): the owner and the
// collaborators with their role; for the owner, role changes and removals; for a manager, the
// editors' removal; the pending invitations (revocable) and the invitation picker for those
// who may invite. Collaborators leave from here too.
const props = defineProps<{ visible: boolean; playlist: PlaylistDetail }>();
const emit = defineEmits<{ close: []; changed: []; left: [] }>();

const api = useApiPlaylistCollab();
const authStore = useAuthStore();

const busy = ref<number | null>(null);
const error = ref('');
const confirmLeave = ref(false);
const showInvite = ref(false);

const access = computed(() => props.playlist.access);
const myRole = computed(() => access.value?.my_role ?? '');
const isCollaborator = computed(() => myRole.value === 'manager' || myRole.value === 'editor');
// Owner and managers get the pending invitations too
const all = computed<PlaylistCollaborator[]>(
    () => props.playlist.all_collaborators ?? props.playlist.collaborators ?? [],
);
const members = computed(() => all.value.filter((c) => c.status === 'accepted'));
const pending = computed(() => all.value.filter((c) => c.status === 'pending'));
const isSmart = computed(() => props.playlist.kind === 'smart');

watch(
    () => props.visible,
    (v) => {
        if (v) {
            error.value = '';
            confirmLeave.value = false;
            showInvite.value = false;
        }
    },
);

async function run(userId: number, action: () => Promise<unknown>, failure: string) {
    if (busy.value !== null) return;
    busy.value = userId;
    error.value = '';
    try {
        await action();
        emit('changed');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : failure;
    } finally {
        busy.value = null;
    }
}

const changeRole = (c: PlaylistCollaborator, role: PlaylistCollaboratorRole) =>
    run(c.id, () => api.setRole(props.playlist.uuid, c.id, role), 'Failed to change the role');
const remove = (c: PlaylistCollaborator) =>
    run(c.id, () => api.remove(props.playlist.uuid, c.id), 'Failed to remove the collaborator');

async function leave() {
    if (busy.value !== null) return;
    busy.value = authStore.user?.id ?? 0;
    error.value = '';
    try {
        await api.leave(props.playlist.uuid);
        emit('left');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to leave the playlist';
    } finally {
        busy.value = null;
    }
}

function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') emit('close');
}
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-end justify-center bg-black/60 backdrop-blur-sm
                sm:items-center sm:p-4"
            @click.self="emit('close')"
            @keydown="onKeydown"
        >
            <div
                class="border-border bg-panel flex max-h-[85dvh] w-full max-w-md flex-col
                    rounded-t-2xl border shadow-2xl sm:rounded-xl"
                role="dialog"
                aria-modal="true"
                aria-label="Collaborators"
            >
                <div
                    class="border-border flex shrink-0 items-center justify-between border-b px-4
                        py-3"
                >
                    <div class="flex items-center gap-2.5">
                        <div class="bg-lava/10 flex h-6 w-6 items-center justify-center rounded-lg">
                            <Icon name="heroicons:user-group" size="13" class="text-lava" />
                        </div>
                        <div>
                            <h2 class="text-sm font-semibold text-white">Collaborators</h2>
                            <p class="text-dim text-[10px] leading-tight">
                                {{ members.length + 1 }}
                                {{ members.length === 0 ? 'member' : 'members' }}
                            </p>
                        </div>
                    </div>
                    <button
                        class="text-dim flex items-center justify-center rounded-lg p-1.5
                            transition-colors hover:bg-white/5 hover:text-white"
                        aria-label="Close"
                        @click="emit('close')"
                    >
                        <Icon name="heroicons:x-mark" size="16" />
                    </button>
                </div>

                <div class="min-h-0 flex-1 space-y-4 overflow-y-auto p-4">
                    <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
                    <p v-if="isSmart" class="text-dim text-[11px]">
                        Smart playlists cannot be collaborative: their rules belong to their owner.
                    </p>

                    <!-- Members -->
                    <div class="divide-border divide-y">
                        <div class="flex items-center gap-2.5 py-2">
                            <SocialUserAvatar
                                :username="playlist.owner.username"
                                :user-id="playlist.owner.id"
                                size="sm"
                            />
                            <NuxtLink
                                :to="`/u/${encodeURIComponent(playlist.owner.username)}`"
                                class="min-w-0 flex-1 truncate text-xs font-medium text-white
                                    hover:underline"
                            >
                                {{ playlist.owner.username }}
                            </NuxtLink>
                            <span class="text-lava text-[10px] font-semibold uppercase">Owner</span>
                        </div>
                        <div
                            v-for="c in members"
                            :key="c.id"
                            class="flex items-center gap-2.5 py-2"
                        >
                            <SocialUserAvatar
                                :username="c.username"
                                :display-name="c.display_name"
                                :user-id="c.id"
                                :avatar-version="c.avatar_version"
                                size="sm"
                            />
                            <NuxtLink
                                :to="`/u/${encodeURIComponent(c.username)}`"
                                class="min-w-0 flex-1 truncate text-xs text-white hover:underline"
                            >
                                {{ c.display_name || c.username }}
                                <span v-if="c.id === authStore.user?.id" class="text-dim">
                                    (you)
                                </span>
                            </NuxtLink>
                            <select
                                v-if="myRole === 'owner'"
                                :value="c.role"
                                :disabled="busy !== null"
                                class="border-border bg-surface text-dim rounded-md border px-1.5
                                    py-1 text-[11px] focus:outline-none"
                                :aria-label="`Role of ${c.username}`"
                                @change="
                                    changeRole(
                                        c,
                                        ($event.target as HTMLSelectElement)
                                            .value as PlaylistCollaboratorRole,
                                    )
                                "
                            >
                                <option
                                    v-for="r in PLAYLIST_ROLE_OPTIONS"
                                    :key="r.value"
                                    :value="r.value"
                                >
                                    {{ r.label }}
                                </option>
                            </select>
                            <span v-else class="text-dim text-[10px] font-semibold uppercase">
                                {{ playlistRoleLabel(c.role) }}
                            </span>
                            <button
                                v-if="
                                    c.id !== authStore.user?.id && canRemoveCollaborator(myRole, c)
                                "
                                type="button"
                                class="text-dim hover:text-lava shrink-0 rounded p-1
                                    transition-colors disabled:opacity-50"
                                :disabled="busy !== null"
                                :title="`Remove ${c.username}`"
                                :aria-label="`Remove ${c.username}`"
                                @click="remove(c)"
                            >
                                <Icon name="heroicons:user-minus" size="14" />
                            </button>
                        </div>
                    </div>

                    <!-- Pending invitations (owner and managers) -->
                    <div v-if="pending.length > 0">
                        <h3 class="text-dim mb-1 text-[11px] font-medium tracking-wider uppercase">
                            Invited
                        </h3>
                        <div class="divide-border divide-y">
                            <div
                                v-for="c in pending"
                                :key="c.id"
                                class="flex items-center gap-2.5 py-2 opacity-80"
                            >
                                <SocialUserAvatar
                                    :username="c.username"
                                    :display-name="c.display_name"
                                    :user-id="c.id"
                                    :avatar-version="c.avatar_version"
                                    size="xs"
                                />
                                <span class="min-w-0 flex-1 truncate text-xs text-white">
                                    {{ c.display_name || c.username }}
                                </span>
                                <span class="text-dim text-[10px]">
                                    {{ playlistRoleLabel(c.role) }}, pending
                                </span>
                                <button
                                    v-if="canRemoveCollaborator(myRole, c)"
                                    type="button"
                                    class="text-dim hover:text-lava shrink-0 rounded px-1.5 py-0.5
                                        text-[10px] transition-colors disabled:opacity-50"
                                    :disabled="busy !== null"
                                    @click="remove(c)"
                                >
                                    Revoke
                                </button>
                            </div>
                        </div>
                    </div>

                    <!-- Invite -->
                    <div v-if="access?.can_invite">
                        <button
                            v-if="!showInvite"
                            type="button"
                            class="border-border hover:border-lava/40 hover:bg-lava/10 flex w-full
                                items-center justify-center gap-1.5 rounded-lg border border-dashed
                                py-2 text-xs text-white transition-all"
                            @click="showInvite = true"
                        >
                            <Icon name="heroicons:user-plus" size="14" />
                            Invite collaborators
                        </button>
                        <PlaylistCollabInvitePicker
                            v-else
                            :uuid="playlist.uuid"
                            :my-role="myRole"
                            @invited="emit('changed')"
                        />
                    </div>
                </div>

                <div
                    v-if="isCollaborator"
                    class="border-border flex shrink-0 items-center justify-between gap-2 border-t
                        px-4 py-3"
                >
                    <span class="text-dim text-[11px]">
                        You are {{ myRole === 'manager' ? 'a manager' : 'an editor' }}
                    </span>
                    <div v-if="confirmLeave" class="flex items-center gap-2">
                        <span class="text-dim text-[11px]">Leave this playlist?</span>
                        <button
                            type="button"
                            class="text-dim rounded-lg px-2 py-1 text-xs hover:text-white"
                            @click="confirmLeave = false"
                        >
                            Cancel
                        </button>
                        <button
                            type="button"
                            class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1 text-xs
                                font-semibold text-white disabled:opacity-50"
                            :disabled="busy !== null"
                            @click="leave"
                        >
                            Leave
                        </button>
                    </div>
                    <button
                        v-else
                        type="button"
                        class="border-border hover:border-lava/30 hover:text-lava text-dim flex
                            items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs
                            transition-all"
                        @click="confirmLeave = true"
                    >
                        <Icon name="heroicons:arrow-right-start-on-rectangle" size="14" />
                        Leave
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
