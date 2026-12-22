<script setup lang="ts">
import type { SwipeConfig, SwipeSession } from '~/types/swipe';

// Swipe Match (docs/SWIPE_MATCH.md): invitations, running sessions, past ones, and the creation.
// ?with=<userId> (button of a profile) opens the creation with this person chosen.
definePageMeta({ middleware: ['auth'], permissions: ['swipe:use'] });
useHead({ title: 'Swipe Match' });

const api = useApiSwipe();
const perms = useMyPermissions();
const route = useRoute();
const jobStatus = useJobStatusStore();

const config = ref<SwipeConfig | null>(null);
const sessions = ref<SwipeSession[]>([]);
const loading = ref(true);
const error = ref('');
const busy = ref('');
const creating = ref(false);

const groups = computed(() => groupSwipeSessions(sessions.value));
const canCreate = computed(() => !!config.value?.enabled && perms.has('swipe:create'));
const preselect = computed(() => Number(route.query.with) || null);

async function load() {
    try {
        config.value ??= await api.fetchConfig();
        sessions.value = config.value.enabled ? await api.fetchSessions() : [];
        error.value = '';
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load your sessions';
    } finally {
        loading.value = false;
    }
}

async function answer(s: SwipeSession, join: boolean) {
    if (busy.value) return;
    busy.value = s.id;
    error.value = '';
    try {
        if (join) {
            await api.joinSession(s.id);
            await navigateTo(swipePath(s.id));
        } else {
            await api.leaveSession(s.id);
            sessions.value = sessions.value.filter((x) => x.id !== s.id);
        }
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Something went wrong';
        await load();
    } finally {
        busy.value = '';
    }
}

let unsubs: (() => void)[] = [];
onMounted(async () => {
    unsubs = (
        ['swipe:invitations_changed', 'swipe:session', 'swipe:removed', 'swipe:match'] as const
    ).map((type) => onSSEEvent(type, () => void load()));
    await load();
    if (preselect.value && canCreate.value) creating.value = true;
});
onBeforeUnmount(() => {
    for (const u of unsubs) u();
});
watch(() => jobStatus.lastReconnectedAt, load);

function closeCreation() {
    creating.value = false;
    if (route.query.with && route.path === '/match') void navigateTo('/match', { replace: true });
}
</script>

<template>
    <div class="mx-auto max-w-415 p-4 sm:px-5 lg:py-6">
        <div class="mb-6 flex flex-wrap items-end gap-4">
            <div>
                <h1 class="flex items-center gap-2 text-lg font-semibold text-white">
                    <Icon name="heroicons:heart" size="18" class="text-lava" />
                    Swipe Match
                </h1>
                <p class="text-dim mt-0.5 text-xs">
                    Swipe the same videos as your friends, and watch the ones you all like.
                </p>
            </div>
            <button
                v-if="canCreate"
                type="button"
                class="bg-lava hover:bg-lava/90 ml-auto flex items-center gap-1.5 rounded-lg px-3
                    py-1.5 text-xs font-medium text-white transition-colors"
                @click="creating = true"
            >
                <Icon name="heroicons:plus" size="13" />
                New session
            </button>
        </div>

        <ErrorAlert v-if="error" :message="error" class="mb-4" />
        <div v-if="loading" class="flex h-48 items-center justify-center">
            <LoadingSpinner label="Loading sessions..." />
        </div>
        <p v-else-if="config && !config.enabled" class="text-dim py-16 text-center text-xs">
            Swipe Match is turned off on this server.
        </p>
        <template v-else>
            <MatchSessionSection
                title="Invitations"
                :sessions="groups.invitations"
                :busy="busy"
                @join="answer($event, true)"
                @decline="answer($event, false)"
            />
            <MatchSessionSection title="Going on" :sessions="groups.running" :busy="busy" />
            <MatchSessionSection title="Over" :sessions="groups.over" :busy="busy" />
            <div
                v-if="!sessions.length && !error"
                class="border-border text-dim flex flex-col items-center gap-2 rounded-xl border
                    border-dashed py-14 text-center text-xs"
            >
                <Icon name="heroicons:heart" size="24" />
                <span class="text-white">Nothing to swipe yet</span>
                Pick a few friends: only the videos everyone likes come out.
            </div>
        </template>

        <MatchCreateDialog
            v-if="creating && config"
            visible
            :config="config"
            :preselect="preselect"
            @close="closeCreation"
        />
    </div>
</template>
