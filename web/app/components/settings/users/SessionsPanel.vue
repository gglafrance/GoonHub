<script setup lang="ts">
import type { UserSession } from '~/types/sessions';

// Settings > Users > Active sessions: every signed-in device (sessions:view_all), signing one
// out (sessions:revoke_all), and signing everyone out (sessions:revoke_everyone, confirmed;
// one's own session is kept). docs/SESSIONS.md
const emit = defineEmits<{
    message: [text: string];
    error: [text: string];
}>();

const perms = useMyPermissions();
const { fetchAdminSessions, revokeAdminSession, revokeEveryone } = useApiSessions();

const canView = computed(() => perms.has('sessions:view_all'));
const canRevoke = computed(() => perms.has('sessions:revoke_all'));
const canRevokeEveryone = computed(() => perms.has('sessions:revoke_everyone'));
const isSuperuser = perms.isSuperuser;

const sessions = ref<UserSession[]>([]);
const total = ref(0);
const loading = ref(false);
const query = ref('');
const revoking = ref<Set<string>>(new Set());
const confirmEveryone = ref(false);
const revokingEveryone = ref(false);

const shown = computed(() => sortSessions(filterSessions(sessions.value, query.value)));
const userCount = computed(() => new Set(sessions.value.map((s) => s.user_id)).size);

const load = async () => {
    if (!canView.value) return;
    loading.value = true;
    try {
        const data = await fetchAdminSessions();
        sessions.value = data?.sessions ?? [];
        total.value = data?.total ?? sessions.value.length;
    } catch (e: unknown) {
        emit('error', e instanceof Error ? e.message : 'Failed to load sessions');
    } finally {
        loading.value = false;
    }
};

onMounted(load);

const revoke = async (session: UserSession) => {
    revoking.value = new Set(revoking.value).add(session.id);
    try {
        await revokeAdminSession(session.id);
        sessions.value = sessions.value.filter((s) => s.id !== session.id);
        total.value = Math.max(0, total.value - 1);
        emit('message', `${session.username}: ${session.device} was signed out`);
    } catch (e: unknown) {
        emit('error', e instanceof Error ? e.message : 'Failed to sign the session out');
    } finally {
        const next = new Set(revoking.value);
        next.delete(session.id);
        revoking.value = next;
    }
};

const signOutEveryone = async () => {
    confirmEveryone.value = false;
    revokingEveryone.value = true;
    try {
        const res = await revokeEveryone();
        const n = res?.revoked ?? 0;
        emit('message', `${n} session${n === 1 ? ' was' : 's were'} signed out`);
        await load();
    } catch (e: unknown) {
        emit('error', e instanceof Error ? e.message : 'Failed to sign everyone out');
    } finally {
        revokingEveryone.value = false;
    }
};
</script>

<template>
    <div class="glass-panel p-5">
        <div class="mb-1 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-white">Active Sessions</h3>
            <button
                v-if="canRevokeEveryone"
                :disabled="revokingEveryone"
                class="rounded-lg bg-red-600 px-3 py-1.5 text-[11px] font-semibold text-white
                    transition-all hover:bg-red-500 disabled:cursor-not-allowed disabled:opacity-40"
                @click="confirmEveryone = true"
            >
                Sign out everyone
            </button>
        </div>
        <p v-if="canView" class="text-dim mb-3 text-xs">
            {{ total }} signed-in device{{ total === 1 ? '' : 's' }} across
            {{ userCount }} account{{ userCount === 1 ? '' : 's' }}.
        </p>

        <template v-if="canView">
            <input
                v-model="query"
                type="search"
                placeholder="Filter by user, device, IP..."
                class="border-border bg-void/80 placeholder-dim/50 focus:border-lava/40
                    focus:ring-lava/20 mb-2 w-full rounded-lg border px-3 py-2 text-xs text-white
                    transition-all focus:ring-1 focus:outline-none sm:max-w-xs"
            />
            <div v-if="loading && sessions.length === 0" class="text-dim py-6 text-center text-xs">
                Loading...
            </div>
            <div v-else-if="shown.length === 0" class="text-dim py-6 text-center text-xs">
                No session.
            </div>
            <ul v-else class="divide-border/50 max-h-120 divide-y overflow-y-auto pr-1">
                <SettingsSessionsSessionRow
                    v-for="s in shown"
                    :key="s.id"
                    :session="s"
                    show-user
                    :can-revoke="canRevoke"
                    :revoking="revoking.has(s.id)"
                    @revoke="revoke(s)"
                />
            </ul>
        </template>
        <p v-else class="text-dim text-xs">
            Sign every user out at once, for example after a leak. Your own session is kept.
        </p>

        <UiConfirmModal
            :visible="confirmEveryone"
            title="Sign out everyone?"
            confirm-label="Sign out everyone"
            icon="heroicons:exclamation-triangle"
            @close="confirmEveryone = false"
            @confirm="signOutEveryone"
        >
            <p>
                Every session of every user will be revoked: they will all have to sign in again.
                Only your current session is kept.
            </p>
            <p v-if="!isSuperuser">Superuser accounts stay signed in.</p>
        </UiConfirmModal>
    </div>
</template>
