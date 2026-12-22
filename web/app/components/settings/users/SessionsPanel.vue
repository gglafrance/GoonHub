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
    <div class="space-y-3">
        <div class="flex flex-wrap items-center gap-3">
            <input
                v-if="canView"
                v-model="query"
                type="search"
                placeholder="User, device or IP"
                aria-label="Filter the sessions"
                class="settings-input w-full sm:w-64"
            />
            <p class="text-dim text-[13px]">
                <template v-if="canView">
                    {{ total }} device{{ total === 1 ? '' : 's' }}, {{ userCount }} account{{
                        userCount === 1 ? '' : 's'
                    }}
                </template>
                <template v-else>
                    Signs every user out at once, for example after a leak. You stay signed in.
                </template>
            </p>
            <button
                v-if="canRevokeEveryone"
                type="button"
                :disabled="revokingEveryone"
                class="settings-button-danger sm:ml-auto"
                @click="confirmEveryone = true"
            >
                Sign out everyone
            </button>
        </div>

        <template v-if="canView">
            <SettingsLoading v-if="loading && sessions.length === 0" />
            <p
                v-else-if="shown.length === 0"
                class="settings-panel text-dim py-8 text-center text-[13px]"
            >
                No session matches.
            </p>
            <ul v-else class="settings-panel divide-border divide-y px-4 sm:px-5">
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
