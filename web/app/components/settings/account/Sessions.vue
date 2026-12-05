<script setup lang="ts">
import type { UserSession } from '~/types/sessions';

// Settings > Account > Sessions: the devices signed in to this account (sessions:view_own),
// signing one or all the others out (sessions:revoke_own). docs/SESSIONS.md
const perms = useMyPermissions();
const { fetchMySessions, revokeMySession, revokeMyOtherSessions } = useApiSessions();

const sessions = ref<UserSession[]>([]);
const loading = ref(false);
const error = ref('');
const notice = ref('');
const revoking = ref<Set<string>>(new Set());
const confirmOthers = ref(false);
const revokingOthers = ref(false);

const canRevoke = computed(() => perms.has('sessions:revoke_own'));
const sorted = computed(() => sortSessions(sessions.value));
const otherCount = computed(() => sessions.value.filter((s) => !s.current).length);

const load = async () => {
    loading.value = true;
    error.value = '';
    try {
        const data = await fetchMySessions();
        sessions.value = data?.sessions ?? [];
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load sessions';
    } finally {
        loading.value = false;
    }
};

onMounted(load);

const revoke = async (session: UserSession) => {
    error.value = '';
    notice.value = '';
    revoking.value = new Set(revoking.value).add(session.id);
    try {
        await revokeMySession(session.id);
        sessions.value = sessions.value.filter((s) => s.id !== session.id);
        notice.value = `${session.device} was signed out`;
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to sign the device out';
    } finally {
        const next = new Set(revoking.value);
        next.delete(session.id);
        revoking.value = next;
    }
};

const revokeOthers = async () => {
    confirmOthers.value = false;
    error.value = '';
    notice.value = '';
    revokingOthers.value = true;
    try {
        const res = await revokeMyOtherSessions();
        const n = res?.revoked ?? 0;
        notice.value =
            n === 1 ? '1 other session was signed out' : `${n} other sessions were signed out`;
        await load();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to sign the other sessions out';
    } finally {
        revokingOthers.value = false;
    }
};

defineExpose({ reload: load });
</script>

<template>
    <div class="glass-panel p-5">
        <div class="mb-1 flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold text-white">Sessions</h3>
            <button
                v-if="canRevoke && otherCount > 0"
                :disabled="revokingOthers"
                class="border-border hover:border-lava/40 hover:text-lava text-dim rounded-lg border
                    px-3 py-1.5 text-[11px] font-medium transition-colors
                    disabled:cursor-not-allowed disabled:opacity-40"
                @click="confirmOthers = true"
            >
                Sign out all other sessions
            </button>
        </div>
        <p class="text-dim mb-3 text-xs">
            Devices signed in to your account. Sign out the ones you do not recognize, then change
            your password.
        </p>

        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava mb-3 rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <div
            v-if="notice"
            class="border-emerald/20 bg-emerald/5 text-emerald mb-3 rounded-lg border px-3 py-2
                text-xs"
        >
            {{ notice }}
        </div>

        <div v-if="loading && sessions.length === 0" class="text-dim py-6 text-center text-xs">
            Loading...
        </div>
        <div v-else-if="sessions.length === 0" class="text-dim py-6 text-center text-xs">
            No active session.
        </div>
        <ul v-else class="divide-border/50 divide-y">
            <SettingsSessionsSessionRow
                v-for="s in sorted"
                :key="s.id"
                :session="s"
                :can-revoke="canRevoke"
                :revoking="revoking.has(s.id)"
                @revoke="revoke(s)"
            />
        </ul>

        <UiConfirmModal
            :visible="confirmOthers"
            title="Sign out all other sessions?"
            confirm-label="Sign out"
            icon="heroicons:arrow-right-on-rectangle"
            @close="confirmOthers = false"
            @confirm="revokeOthers"
        >
            <p>
                Every device except this one will be signed out ({{ otherCount }}). They will have
                to sign in again.
            </p>
        </UiConfirmModal>
    </div>
</template>
