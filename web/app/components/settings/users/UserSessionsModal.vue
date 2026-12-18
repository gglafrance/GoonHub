<script setup lang="ts">
import type { AdminUser } from '~/types/admin';
import type { UserSession } from '~/types/sessions';

// Settings > Users > a user > Sessions: the user's signed-in devices (sessions:view_all),
// signing one or all of them out (sessions:revoke_all). docs/SESSIONS.md
const props = defineProps<{
    visible: boolean;
    user: AdminUser | null;
}>();

const emit = defineEmits<{
    close: [];
    revoked: [text: string];
}>();

const perms = useMyPermissions();
const { fetchAdminSessions, revokeAdminSession, revokeUserSessions } = useApiSessions();

const sessions = ref<UserSession[]>([]);
const loading = ref(false);
const error = ref('');
const revoking = ref<Set<string>>(new Set());
const confirmAll = ref(false);

const canRevoke = computed(() => perms.has('sessions:revoke_all'));
const sorted = computed(() => sortSessions(sessions.value));

const load = async () => {
    if (!props.user) return;
    loading.value = true;
    error.value = '';
    try {
        const data = await fetchAdminSessions(props.user.id);
        sessions.value = data?.sessions ?? [];
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load sessions';
    } finally {
        loading.value = false;
    }
};

watch(
    () => [props.visible, props.user?.id],
    () => {
        if (props.visible) {
            sessions.value = [];
            void load();
        }
    },
    { immediate: true },
);

const revoke = async (session: UserSession) => {
    error.value = '';
    revoking.value = new Set(revoking.value).add(session.id);
    try {
        await revokeAdminSession(session.id);
        sessions.value = sessions.value.filter((s) => s.id !== session.id);
        emit('revoked', `${props.user?.username}: ${session.device} was signed out`);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to sign the session out';
    } finally {
        const next = new Set(revoking.value);
        next.delete(session.id);
        revoking.value = next;
    }
};

const revokeAll = async () => {
    confirmAll.value = false;
    if (!props.user) return;
    error.value = '';
    try {
        const res = await revokeUserSessions(props.user.id);
        const n = res?.revoked ?? 0;
        emit(
            'revoked',
            `${props.user.username} was signed out of ${n} session${n === 1 ? '' : 's'}`,
        );
        await load();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to sign the user out';
    }
};

const handleEscape = (e: KeyboardEvent) => {
    if (props.visible && !confirmAll.value && e.key === 'Escape') emit('close');
};
onMounted(() => window.addEventListener('keydown', handleEscape));
onUnmounted(() => window.removeEventListener('keydown', handleEscape));
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <div
                class="glass-panel border-border flex max-h-[85vh] w-full max-w-lg flex-col border
                    p-5"
            >
                <div class="mb-3 flex items-center justify-between gap-2">
                    <h3 class="text-sm font-semibold text-white">
                        Sessions of <span class="text-lava">{{ user?.username }}</span>
                    </h3>
                    <button
                        class="text-dim transition-colors hover:text-white"
                        aria-label="Close"
                        @click="emit('close')"
                    >
                        <Icon name="heroicons:x-mark" size="18" />
                    </button>
                </div>

                <div
                    v-if="error"
                    class="border-lava/20 bg-lava/5 text-lava mb-3 rounded-lg border px-3 py-2
                        text-xs"
                >
                    {{ error }}
                </div>

                <div class="min-h-0 flex-1 overflow-y-auto">
                    <div
                        v-if="loading && sessions.length === 0"
                        class="text-dim py-6 text-center text-xs"
                    >
                        Loading...
                    </div>
                    <div
                        v-else-if="sessions.length === 0"
                        class="text-dim py-6 text-center text-xs"
                    >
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
                </div>

                <div
                    v-if="canRevoke && sessions.some((s) => !s.current)"
                    class="border-border mt-3 flex justify-end border-t pt-3"
                >
                    <button
                        class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-[11px]
                            font-semibold text-white transition-all"
                        @click="confirmAll = true"
                    >
                        Sign out everywhere
                    </button>
                </div>
            </div>
        </div>

        <UiConfirmModal
            :visible="confirmAll"
            :title="`Sign ${user?.username} out everywhere?`"
            confirm-label="Sign out"
            icon="heroicons:arrow-right-on-rectangle"
            @close="confirmAll = false"
            @confirm="revokeAll"
        >
            <p>Every device of this account will have to sign in again.</p>
        </UiConfirmModal>
    </Teleport>
</template>
