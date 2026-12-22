<script setup lang="ts">
import type { SwipeConfig, SwipeSession } from '~/types/swipe';

// A Swipe Match session: the invitation, then the cards with the matches (a tab on phones, a
// side column from lg), or the matches alone once it is over.
definePageMeta({
    middleware: ['auth'],
    permissions: ['swipe:use'],
    key: (route) => `match-${String(route.params.id)}`,
});

const id = String(useRoute().params.id);
const api = useApiSwipe();
const store = useSwipeStore();
const live = useSwipeSession(id);
const { session, matches, loading, error, gone, busy } = live;
useHead({ title: computed(() => session.value?.name ?? 'Swipe Match') });

const config = ref<SwipeConfig | null>(null);
const tab = ref<'swipe' | 'matches'>('swipe');
const managing = ref(false);
const watching = ref(false);

const swiping = computed(() => !!session.value?.running && session.value.joined);

onMounted(async () => {
    store.activeSession = id;
    store.dismissSession(id);
    try {
        config.value = await api.fetchConfig();
    } catch {
        // only the actions that need the limits are missing
    }
});
onBeforeUnmount(() => {
    if (store.activeSession === id) store.activeSession = null;
});

const join = async () => {
    if (await live.run(() => api.joinSession(id))) await live.loadMatches();
};
const change = (action: () => Promise<SwipeSession | null>) => live.run(action);
async function quit(action: () => Promise<void>) {
    const done = async () => {
        await action();
        return null;
    };
    if (await live.run(done)) await navigateTo('/match', { replace: true });
}
</script>

<template>
    <div
        class="mx-auto flex h-[calc(100dvh-var(--app-header-h)-var(--app-bottom-nav-h))] max-w-6xl
            flex-col gap-3 overflow-x-clip p-3 sm:p-5"
    >
        <div v-if="gone" class="flex flex-1 flex-col items-center justify-center gap-3 text-center">
            <p class="text-sm text-white">{{ gone }}</p>
            <NuxtLink to="/match" class="text-lava text-xs hover:underline">All sessions</NuxtLink>
        </div>
        <div v-else-if="loading" class="flex flex-1 items-center justify-center">
            <LoadingSpinner label="Loading the session..." />
        </div>
        <ErrorAlert v-else-if="!session" :message="error" />
        <template v-else>
            <MatchSessionHeader :session="session" @manage="managing = true" />
            <MatchInvitation
                v-if="!session.joined"
                :session="session"
                :busy="busy"
                :error="error"
                @join="join"
                @decline="quit(() => api.leaveSession(id))"
            />
            <template v-else>
                <div v-if="swiping" class="bg-surface flex gap-1 rounded-lg p-1 lg:hidden">
                    <button
                        v-for="t in ['swipe', 'matches'] as const"
                        :key="t"
                        type="button"
                        class="flex-1 rounded-md py-1.5 text-xs font-medium capitalize
                            transition-colors"
                        :class="tab === t ? 'bg-lava/15 text-lava' : 'text-dim'"
                        :aria-pressed="tab === t"
                        @click="tab = t"
                    >
                        {{ t }}{{ t === 'matches' && matches.length ? ` (${matches.length})` : '' }}
                    </button>
                </div>
                <div class="flex min-h-0 flex-1 gap-6">
                    <!-- Kept alive behind the Matches tab: the cards and the votes on their way stay -->
                    <MatchSwipe
                        v-if="swiping"
                        class="min-w-0 flex-1 lg:flex"
                        :class="{ 'max-lg:hidden': tab !== 'swipe' }"
                        :session="session"
                        :paused="managing || watching"
                        @results="tab = 'matches'"
                        @matched="live.loadMatches"
                        @changed="live.refresh"
                        @more="managing = true"
                    />
                    <aside
                        class="flex min-h-0 flex-col gap-4"
                        :class="
                            swiping
                                ? ['w-full lg:w-80', { 'max-lg:hidden': tab !== 'matches' }]
                                : 'mx-auto w-full max-w-xl'
                        "
                    >
                        <MatchPeople v-if="swiping" :session="session" class="max-lg:hidden" />
                        <MatchResults
                            class="flex-1"
                            :session="session"
                            :matches="matches"
                            :together="!!config?.together"
                            @dialog="watching = $event"
                        />
                    </aside>
                </div>
            </template>
            <MatchManageDialog
                v-if="managing"
                :session="session"
                :config="config"
                :busy="busy"
                :error="error"
                @close="managing = false"
                @invite="change(() => api.invite(id, $event, true))"
                @remove="change(() => api.removeParticipant(id, $event))"
                @extend="change(() => api.extendSession(id, $event))"
                @end="change(() => api.endSession(id))"
                @delete="quit(() => api.deleteSession(id))"
                @leave="quit(() => api.leaveSession(id))"
            />
        </template>
    </div>
</template>
