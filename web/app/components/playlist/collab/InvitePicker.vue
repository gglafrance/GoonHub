<script setup lang="ts">
import type {
    PlaylistCollabCandidate,
    PlaylistCollaboratorRole,
    PlaylistRole,
} from '~/types/playlist';

// Picks users to invite to a playlist (docs/COLLABORATIVE_PLAYLISTS.md): friends first, other
// users when searching (with playlists:collaborate_any_user). Users who cannot be invited show
// why (already in it, invitations off, friends only...). The role is chosen before inviting.
const props = defineProps<{ uuid: string; myRole: PlaylistRole | '' }>();
const emit = defineEmits<{ invited: [] }>();

const api = useApiPlaylistCollab();
const perms = useMyPermissions();

const query = ref('');
const candidates = ref<PlaylistCollabCandidate[]>([]);
const loading = ref(true);
const error = ref('');
const sending = ref<number | null>(null);
const roles = computed(() => invitableRoles(props.myRole));
const role = ref<PlaylistCollaboratorRole>('editor');
const canSearchAll = computed(() => perms.has('playlists:collaborate_any_user'));
let timer: ReturnType<typeof setTimeout> | null = null;
let seq = 0;

async function load() {
    const mine = ++seq;
    loading.value = true;
    try {
        const list = await api.fetchCandidates(props.uuid, query.value.trim());
        if (mine === seq) candidates.value = list;
    } catch (e: unknown) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load users';
    } finally {
        if (mine === seq) loading.value = false;
    }
}

onMounted(load);
onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
});

watch(query, () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(load, 250);
});

async function invite(c: PlaylistCollabCandidate) {
    if (!c.can_invite || sending.value) return;
    sending.value = c.id;
    error.value = '';
    try {
        await api.invite(props.uuid, c.id, role.value);
        c.can_invite = false;
        c.reason = 'pending';
        emit('invited');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to invite';
    } finally {
        sending.value = null;
    }
}
</script>

<template>
    <div class="space-y-2">
        <div class="flex flex-wrap items-center gap-2">
            <input
                v-model="query"
                type="search"
                :placeholder="canSearchAll ? 'Search friends and users' : 'Search friends'"
                class="border-border bg-surface focus:border-lava/40 min-w-0 flex-1 rounded-md
                    border px-2.5 py-1.5 text-xs text-white outline-none placeholder:text-white/30"
            />
            <div v-if="roles.length > 1" class="bg-surface flex gap-0.5 rounded-lg p-0.5">
                <button
                    v-for="r in roles"
                    :key="r.value"
                    type="button"
                    class="rounded-md px-2 py-1 text-[11px] font-medium transition-all"
                    :class="role === r.value ? 'bg-lava/15 text-lava' : 'text-dim hover:text-white'"
                    :title="r.description"
                    @click="role = r.value"
                >
                    {{ r.label }}
                </button>
            </div>
        </div>
        <p class="text-dim text-[11px]">
            {{ roles.find((r) => r.value === role)?.description }}
        </p>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
        <div class="max-h-56 overflow-y-auto">
            <div v-if="loading && candidates.length === 0" class="flex justify-center py-4">
                <LoadingSpinner />
            </div>
            <p v-else-if="candidates.length === 0" class="text-dim py-4 text-center text-[11px]">
                {{
                    query
                        ? 'Nobody found.'
                        : 'No friend to invite yet: add some from the Friends page.'
                }}
            </p>
            <div
                v-for="c in candidates"
                :key="c.id"
                class="flex items-center gap-2.5 rounded-md px-2 py-1.5"
                :class="c.can_invite ? 'hover:bg-white/[0.04]' : 'opacity-50'"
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
                    <span v-if="c.display_name" class="text-dim font-mono text-[10px]">
                        @{{ c.username }}
                    </span>
                    <span v-if="!c.friend" class="text-dim ml-1 text-[9px] uppercase">
                        not a friend
                    </span>
                </span>
                <button
                    v-if="c.can_invite"
                    type="button"
                    class="border-lava/30 text-lava hover:bg-lava/10 shrink-0 rounded-md border px-2
                        py-0.5 text-[11px] font-medium transition-colors disabled:opacity-50"
                    :disabled="sending !== null"
                    @click="invite(c)"
                >
                    {{ sending === c.id ? 'Inviting' : 'Invite' }}
                </button>
                <span v-else class="text-dim shrink-0 text-[10px]">
                    {{ inviteBlockerLabel(c.reason) }}
                </span>
            </div>
        </div>
    </div>
</template>
