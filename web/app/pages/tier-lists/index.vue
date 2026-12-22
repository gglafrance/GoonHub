<script setup lang="ts">
import type { RankedType } from '~/types/duels';
import type { TierListCard, TierListsPage } from '~/types/tierLists';

// Tier lists (docs/TIER_LISTS.md): mine, and those of the others I may see. "?create=actor" opens
// the creation form (from the ranking with "&source=ranked"); "?scope=others&user_id=" lists one
// user's (profiles).
definePageMeta({ middleware: ['auth'], permissions: ['tier_lists:view'] });
useHead({ title: 'Tier lists' });

const LIMIT = 24;
const store = useDuelsStore();
const api = useApiTierLists();
const route = useRoute();
const router = useRouter();
const patchQuery = useUrlQueryPatch();

const TABS = [
    { id: 'mine', label: 'Mine' },
    { id: 'friends', label: 'Friends and follows' },
    { id: 'others', label: 'Everyone' },
] as const;
type Scope = (typeof TABS)[number]['id'];
const TYPES: ('' | RankedType)[] = ['', ...RANKED_TYPES.map((t) => t.value)];
const scope = computed<Scope>(() =>
    queryEnum(route.query.scope, ['mine', 'friends', 'others'], 'mine'),
);
const type = computed(() => queryEnum(route.query.type, TYPES, ''));
const page = computed({
    get: () => queryPositiveInt(route.query.page, 1),
    set: (n) => patchQuery({ page: unlessDefault(n, 1) }),
});
const userId = computed(() => queryPositiveInt(route.query.user_id, 0));
const createType = computed(() => queryEnum(route.query.create, TYPES, ''));

const data = ref<TierListsPage | null>(null);
const loadingConfig = ref(!store.config);
const loading = ref(false);
const error = ref('');
const creating = ref(false);
const deleting = ref<TierListCard | null>(null);
const unpublishing = ref<TierListCard | null>(null);

let seq = 0;
async function load() {
    if (!store.canViewTierLists) return;
    const mine = ++seq;
    loading.value = true;
    error.value = '';
    try {
        const res = await api.fetchTierLists({
            scope: scope.value === 'mine' ? 'mine' : 'others',
            related: scope.value === 'friends',
            type: type.value,
            user_id: scope.value === 'mine' ? 0 : userId.value,
            page: page.value,
            limit: LIMIT,
        });
        if (mine === seq) data.value = res;
    } catch (e) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load';
    } finally {
        if (mine === seq) loading.value = false;
    }
}
watch([scope, type, page, userId], () => {
    data.value = null;
    void load();
});
onMounted(async () => {
    await store.ensureLoaded();
    loadingConfig.value = false;
    if (createType.value && store.canCreateTierLists) creating.value = true;
    void load();
});

const atLimit = computed(
    () =>
        scope.value === 'mine' &&
        !!data.value?.max_per_user &&
        !type.value &&
        data.value.total >= data.value.max_per_user,
);
const setScope = (id: Scope) =>
    patchQuery({ scope: unlessDefault(id, 'mine'), page: undefined, user_id: undefined });

function closeCreate() {
    creating.value = false;
    if (route.query.create) patchQuery({ create: undefined, source: undefined });
}
async function act(run: () => Promise<unknown>, fallback: string) {
    error.value = '';
    try {
        await run();
        await load();
    } catch (e) {
        error.value = e instanceof Error ? e.message : fallback;
    }
}
async function duplicate(list: TierListCard) {
    error.value = '';
    try {
        const copy = await api.duplicateTierList(list.uuid);
        await router.push(`/tier-lists/${copy.uuid}`);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to duplicate';
    }
}
function confirmDelete() {
    const list = deleting.value;
    deleting.value = null;
    if (list) void act(() => api.deleteTierList(list.uuid), 'Failed to delete');
}
function confirmUnpublish() {
    const list = unpublishing.value;
    unpublishing.value = null;
    if (list) void act(() => api.unpublishTierList(list.uuid), 'Failed to save');
}
</script>

<template>
    <div class="mx-auto max-w-7xl px-4 py-5 sm:px-5">
        <div class="mb-4 flex flex-wrap items-center gap-3">
            <h1 class="text-lg font-semibold text-white">Tier lists</h1>
            <button
                v-if="store.canCreateTierLists"
                type="button"
                class="bg-lava hover:bg-lava-glow ml-auto inline-flex items-center gap-1.5
                    rounded-lg px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-50"
                :disabled="atLimit"
                :title="atLimit ? 'You reached the limit: delete one first' : ''"
                @click="creating = true"
            >
                <Icon name="heroicons:plus" size="14" />
                New tier list
            </button>
        </div>

        <div v-if="loadingConfig" class="flex h-[40vh] items-center justify-center">
            <LoadingSpinner label="Loading..." />
        </div>
        <p
            v-else-if="!store.canViewTierLists"
            class="border-border text-dim rounded-xl border border-dashed px-4 py-16 text-center
                text-xs"
        >
            Tier lists are turned off on this server.
        </p>
        <template v-else>
            <div class="mb-5 flex flex-wrap items-center gap-x-4 gap-y-2">
                <div class="border-border flex gap-1 border-b" role="tablist">
                    <button
                        v-for="t in TABS"
                        :key="t.id"
                        type="button"
                        role="tab"
                        :aria-selected="scope === t.id"
                        class="-mb-px border-b-2 px-3 py-2 text-xs font-medium transition-colors"
                        :class="
                            scope === t.id
                                ? 'border-lava text-lava'
                                : 'text-dim border-transparent hover:text-white'
                        "
                        @click="setScope(t.id)"
                    >
                        {{ t.label }}
                    </button>
                </div>
                <select
                    :value="type"
                    aria-label="Type"
                    class="border-border bg-void/80 rounded-md border px-2 py-1.5 text-xs text-white
                        outline-none sm:ml-auto"
                    @change="
                        patchQuery({
                            type: ($event.target as HTMLSelectElement).value,
                            page: undefined,
                        })
                    "
                >
                    <option value="" class="bg-panel">Every type</option>
                    <option
                        v-for="t in RANKED_TYPES"
                        :key="t.value"
                        :value="t.value"
                        class="bg-panel"
                    >
                        {{ t.label }}
                    </option>
                </select>
            </div>

            <UiErrorAlert v-if="error" :message="error" class="mb-4" />
            <div v-if="!data && loading" class="flex h-[40vh] items-center justify-center">
                <LoadingSpinner label="Loading..." />
            </div>
            <p
                v-else-if="data && !data.lists.length"
                class="border-border text-dim rounded-xl border border-dashed px-4 py-16 text-center
                    text-xs"
            >
                {{
                    scope === 'mine'
                        ? 'No tier list yet. Make one by hand, or from your duels.'
                        : 'Nobody shares a tier list with you here.'
                }}
            </p>
            <div
                v-else-if="data"
                class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4"
            >
                <TierListsCard
                    v-for="l in data.lists"
                    :key="l.uuid"
                    :list="l"
                    @duplicate="duplicate(l)"
                    @remove="deleting = l"
                    @unpublish="unpublishing = l"
                />
            </div>
            <Pagination
                v-if="data && data.total > LIMIT"
                v-model="page"
                :total="data.total"
                :limit="LIMIT"
                class="mt-5"
            />
        </template>

        <TierListsCreateModal
            v-if="creating"
            :type="createType || undefined"
            :from-ranking="route.query.source === 'ranked'"
            @close="closeCreate"
        />
        <UiConfirmModal
            :visible="!!deleting"
            title="Delete this tier list?"
            confirm-label="Delete"
            @close="deleting = null"
            @confirm="confirmDelete"
        >
            <p>
                <span class="text-white">{{ deleting?.name }}</span> is deleted for good. Your duels
                and ratings stay.
            </p>
        </UiConfirmModal>
        <UiConfirmModal
            :visible="!!unpublishing"
            title="Make this tier list private?"
            confirm-label="Make private"
            @close="unpublishing = null"
            @confirm="confirmUnpublish"
        >
            <p>
                Only {{ unpublishing?.owner.username }} will see
                <span class="text-white">{{ unpublishing?.name }}</span
                >.
            </p>
        </UiConfirmModal>
    </div>
</template>
