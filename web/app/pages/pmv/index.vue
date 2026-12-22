<script setup lang="ts">
import type { PmvProjectItem, PmvTrackItem } from '~/types/pmv';

// Hub of the PMV generator (docs/PMV.md): the user's PMVs, those shared with them, their
// musics.
definePageMeta({ middleware: ['auth'], permissions: ['pmv:use'] });
useHead({ title: 'PMV' });

type Tab = 'mine' | 'shared' | 'music';
const route = useRoute();
const router = useRouter();
const perms = useMyPermissions();
const pmv = usePmvStore();
const api = useApiPmv();
const LIMIT = 24;

const tabs = computed(() => [
    { id: 'mine' as Tab, label: 'My PMVs' },
    ...(perms.has('pmv:view_shared') ? [{ id: 'shared' as Tab, label: 'Shared with me' }] : []),
    { id: 'music' as Tab, label: 'My music' },
]);
const tab = computed<Tab>(() => tabs.value.find((t) => t.id === route.query.tab)?.id ?? 'mine');
const page = computed(() => Math.max(1, Number(route.query.page) || 1));

const projects = ref<PmvProjectItem[]>([]);
const total = ref(0);
const tracks = ref<PmvTrackItem[]>([]);
const loading = ref(true);
const error = ref('');
const busy = ref('');
const deleting = ref<PmvProjectItem | null>(null);

let asked = 0;
const load = async () => {
    const mine = ++asked;
    loading.value = true;
    error.value = '';
    try {
        if (tab.value === 'music') {
            const list = await api.fetchTracks();
            if (mine === asked) tracks.value = list;
        } else {
            const res = await api.fetchProjects(tab.value, page.value, LIMIT);
            if (mine !== asked) return;
            projects.value = res.projects;
            total.value = res.total;
        }
    } catch (e) {
        if (mine === asked) error.value = (e as Error).message;
    } finally {
        if (mine === asked) loading.value = false;
    }
};
watch([tab, page], ([now], [before]) => {
    // The cards of a tab never show with the actions of another
    if (now !== before) projects.value = [];
    void load();
});
onMounted(() => {
    void pmv.refresh();
    void load();
});

const act = async (p: PmvProjectItem, action: () => Promise<unknown>) => {
    if (busy.value) return;
    busy.value = p.uuid;
    try {
        await action();
        await load();
        void pmv.refresh();
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        busy.value = '';
    }
};
const confirmDelete = () => {
    const p = deleting.value;
    deleting.value = null;
    if (p) void act(p, () => api.deleteProject(p.uuid));
};
const atLimit = computed(() => {
    const c = pmv.config;
    return !!c && c.max_projects_per_user > 0 && c.projects >= c.max_projects_per_user;
});
const goTo = (query: Record<string, string | undefined>) =>
    router.push({ query: { ...route.query, ...query } });
const primaryClass = `bg-lava hover:bg-lava-glow inline-flex items-center gap-1.5 rounded-lg px-3
    py-1.5 text-xs font-semibold text-white transition-all`;
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-5 sm:px-5">
        <div class="mb-5 flex flex-wrap items-center gap-3">
            <h1 class="text-lg font-semibold text-white">PMV</h1>
            <p class="text-dim hidden text-xs md:block">
                Music videos cut on the beat, made from your markers, playlists and scenes.
            </p>
            <NuxtLink
                v-if="pmv.enabled && !atLimit"
                :to="newPmvLocation()"
                :class="[primaryClass, 'ml-auto']"
            >
                <Icon name="heroicons:plus" size="14" />
                New PMV
            </NuxtLink>
            <span v-else-if="atLimit" class="text-dim ml-auto text-xs">
                You have {{ pmv.config?.projects }} PMVs: delete one to make another
            </span>
        </div>

        <UiErrorAlert
            v-if="!pmv.enabled"
            message="The PMV generator is turned off on this server."
        />
        <template v-else>
            <div class="border-border mb-4 flex gap-4 border-b" role="tablist">
                <button
                    v-for="t in tabs"
                    :key="t.id"
                    type="button"
                    role="tab"
                    :aria-selected="tab === t.id"
                    class="-mb-px border-b-2 px-1 pb-2 text-xs font-medium transition-colors"
                    :class="
                        tab === t.id
                            ? 'border-lava text-white'
                            : 'text-dim border-transparent hover:text-white'
                    "
                    @click="goTo({ tab: t.id === 'mine' ? undefined : t.id, page: undefined })"
                >
                    {{ t.label }}
                </button>
            </div>
            <UiErrorAlert v-if="error" :message="error" class="mb-4" />

            <div v-if="tab === 'music'" class="max-w-3xl space-y-4">
                <PmvTrackUpload @uploaded="load" />
                <PmvTrackList v-if="tracks.length" v-model:tracks="tracks" />
            </div>
            <div
                v-else-if="loading && !projects.length"
                class="flex h-[40vh] items-center justify-center"
            >
                <LoadingSpinner label="Loading..." />
            </div>
            <div
                v-else-if="!projects.length"
                class="border-border flex min-h-[40vh] flex-col items-center justify-center
                    rounded-xl border border-dashed p-6 text-center"
            >
                <Icon name="heroicons:musical-note" size="26" class="text-lava mb-3" />
                <h2 class="text-sm font-semibold text-white">
                    {{ tab === 'mine' ? 'No PMV yet' : 'Nothing shared with you' }}
                </h2>
                <template v-if="tab === 'mine'">
                    <p class="text-dim mt-1 max-w-md text-xs">
                        Send a music, choose where the excerpts come from: GoonHub finds the beat
                        and cuts the video for you. Everything can be changed afterwards.
                    </p>
                    <NuxtLink :to="newPmvLocation()" :class="[primaryClass, 'mt-4']">
                        Make the first one
                    </NuxtLink>
                </template>
            </div>
            <template v-else>
                <div
                    class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4"
                    :class="{ 'opacity-60': loading }"
                >
                    <PmvCard
                        v-for="p in projects"
                        :key="p.uuid"
                        :project="p"
                        :mine="tab === 'mine'"
                        :busy="busy === p.uuid"
                        @duplicate="act(p, () => api.duplicateProject(p.uuid))"
                        @unpublish="act(p, () => api.unpublishProject(p.uuid))"
                        @delete="deleting = p"
                    />
                </div>
                <Pagination
                    v-if="total > LIMIT"
                    class="mt-6"
                    :model-value="page"
                    :total="total"
                    :limit="LIMIT"
                    @update:model-value="goTo({ page: $event > 1 ? String($event) : undefined })"
                />
            </template>
        </template>

        <UiConfirmModal
            :visible="!!deleting"
            title="Delete this PMV?"
            confirm-label="Delete"
            icon="heroicons:trash"
            @close="deleting = null"
            @confirm="confirmDelete"
        >
            <p class="text-dim text-xs">
                {{ deleting?.name }} will be deleted. The videos and the music stay.
            </p>
        </UiConfirmModal>
    </div>
</template>
