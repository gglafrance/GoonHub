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
    <div>
        <SettingsSection
            title="Devices"
            description="Where you are signed in. If you do not recognize one, sign it out and change your password."
        >
            <template v-if="canRevoke && otherCount > 0" #actions>
                <button
                    type="button"
                    :disabled="revokingOthers"
                    class="settings-button"
                    @click="confirmOthers = true"
                >
                    Sign out the others
                </button>
            </template>
            <div v-if="error || notice" class="p-3">
                <SettingsNotice :tone="error ? 'error' : 'success'" :message="error || notice" />
            </div>
            <p v-if="!sessions.length" class="text-dim px-5 py-6 text-center text-[13px]">
                {{ loading ? 'Loading…' : 'No active session.' }}
            </p>
            <ul v-else class="divide-border divide-y px-4 sm:px-5">
                <SettingsSessionsSessionRow
                    v-for="s in sorted"
                    :key="s.id"
                    :session="s"
                    :can-revoke="canRevoke"
                    :revoking="revoking.has(s.id)"
                    @revoke="revoke(s)"
                />
            </ul>
        </SettingsSection>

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
