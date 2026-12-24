<script setup lang="ts">
import type { DuelSession, RankedType } from '~/types/duels';

// Duels (docs/DUELS.md): start or go on with a session, and the personal ranking they build.
definePageMeta({ middleware: ['auth'], permissions: ['duels:use'] });
useHead({ title: 'Duels' });

const store = useDuelsStore();
const api = useApiDuels();
const route = useRoute();
const patchQuery = useUrlQueryPatch();

const TABS = [
    { id: 'play', label: 'Duels' },
    { id: 'ranking', label: 'Ranking' },
] as const;
const TYPES = RANKED_TYPES.map((t) => t.value);
const tab = computed(() => (route.query.tab === 'ranking' ? 'ranking' : 'play'));
const type = computed<RankedType>({
    get: () => queryEnum(route.query.type, TYPES, 'scene'),
    set: (value) => patchQuery({ type: unlessDefault(value, 'scene') }),
});

const sessions = ref<DuelSession[]>([]);
const loadingConfig = ref(!store.config);
const error = ref('');

onMounted(async () => {
    await store.ensureLoaded();
    loadingConfig.value = false;
    if (!store.canDuel) return;
    try {
        sessions.value = await api.fetchSessions();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load';
    }
});

async function remove(session: DuelSession) {
    try {
        await api.deleteSession(session.uuid);
        sessions.value = sessions.value.filter((s) => s.uuid !== session.uuid);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to remove';
    }
}
</script>

<template>
    <div class="mx-auto max-w-5xl px-4 py-5 sm:px-5">
        <div class="mb-4">
            <h1 class="text-lg font-semibold text-white">Duels</h1>
            <p class="text-dim mt-0.5 text-xs">
                Two at a time, keep the better one: your own ranking builds itself.
            </p>
        </div>
        <div v-if="loadingConfig" class="flex h-[40vh] items-center justify-center">
            <LoadingSpinner label="Loading..." />
        </div>
        <p
            v-else-if="!store.canDuel"
            class="border-border text-dim rounded-xl border border-dashed px-4 py-16 text-center
                text-xs"
        >
            Duels are turned off on this server.
        </p>
        <template v-else>
            <div class="border-border mb-5 flex gap-1 border-b" role="tablist">
                <button
                    v-for="t in TABS"
                    :key="t.id"
                    type="button"
                    role="tab"
                    :aria-selected="tab === t.id"
                    class="-mb-px border-b-2 px-3 py-2 text-xs font-medium transition-colors"
                    :class="
                        tab === t.id
                            ? 'border-lava text-lava'
                            : 'text-dim border-transparent hover:text-white'
                    "
                    @click="patchQuery({ tab: unlessDefault(t.id, 'play') })"
                >
                    {{ t.label }}
                </button>
            </div>
            <UiErrorAlert v-if="error" :message="error" class="mb-4" />
            <DuelsRanking v-if="tab === 'ranking'" v-model:type="type" />
            <div v-else class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_20rem]">
                <DuelsStartPanel v-model:type="type" />
                <section class="glass-panel p-4">
                    <h2 class="mb-1 text-sm font-semibold text-white">Go on</h2>
                    <p v-if="!sessions.length" class="text-dim py-4 text-xs">
                        Your last duels are kept here.
                    </p>
                    <div v-else class="divide-border divide-y">
                        <DuelsSessionRow
                            v-for="s in sessions"
                            :key="s.uuid"
                            :session="s"
                            @remove="remove(s)"
                        />
                    </div>
                </section>
            </div>
        </template>
    </div>
</template>
