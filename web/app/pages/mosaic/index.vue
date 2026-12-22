<script setup lang="ts">
import type { SavedMosaic } from '~/types/mosaic';

// Hub of the saved mosaics (docs/MOSAIC.md): the user's mosaics (open, rename, duplicate,
// delete) and "New mosaic". Old links `/mosaic?t=...` open the unsaved mosaic they describe.
// Without mosaic:save, only an unsaved mosaic can be opened.
definePageMeta({ middleware: ['auth'], permissions: ['mosaic:use'] });
useHead({ title: 'Mosaics' });

const route = useRoute();
const router = useRouter();
const store = useMosaicsStore();

const legacy = legacyMosaicRedirect(route.query);
if (legacy) await navigateTo(legacy, { replace: true });

const creating = ref(false);
const deleting = ref<SavedMosaic | null>(null);

onMounted(() => {
    if (store.canSave) void store.refresh();
});

const createNew = async () => {
    if (creating.value || store.atLimit) return;
    creating.value = true;
    const m = await store.create([], '', true);
    creating.value = false;
    if (m) await router.push(mosaicPath(m.uuid));
};

const confirmDelete = async () => {
    const m = deleting.value;
    deleting.value = null;
    if (m) await store.remove(m);
};

// Many mosaics: type a part of the name
const query = ref('');
const shown = computed(() => {
    const q = query.value.trim().toLowerCase();
    return q ? store.sorted.filter((m) => m.name.toLowerCase().includes(q)) : store.sorted;
});

const limitText = computed(() =>
    store.maxPerUser > 0 ? `${store.mosaics.length}/${store.maxPerUser}` : '',
);

const primaryClass = `bg-lava hover:bg-lava-glow inline-flex items-center gap-1.5 rounded-lg px-3
    py-1.5 text-xs font-semibold text-white transition-all disabled:cursor-not-allowed
    disabled:opacity-50`;
const secondaryClass = `border-border bg-panel text-dim hover:border-lava/30 hover:text-lava
    inline-flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium
    transition-all`;
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-5 sm:px-5">
        <div class="mb-5 flex flex-wrap items-center gap-3">
            <div class="flex items-baseline gap-2">
                <h1 class="text-lg font-semibold text-white">Mosaics</h1>
                <span v-if="limitText" class="text-dim font-mono text-[11px]">{{ limitText }}</span>
            </div>
            <p class="text-dim hidden text-xs md:block">
                Several videos and markers at once, each with its own sound. Open as many as you
                like, each in its own tab.
            </p>
            <div class="ml-auto flex flex-wrap items-center gap-2">
                <input
                    v-if="store.mosaics.length > 12"
                    v-model="query"
                    type="search"
                    placeholder="Find a mosaic"
                    aria-label="Find a mosaic"
                    class="border-border bg-void/60 w-44 rounded-lg border px-3 py-1.5 text-xs
                        text-white placeholder-white/30 focus:border-white/20 focus:outline-none"
                />
                <NuxtLink
                    :to="MOSAIC_DRAFT_PATH"
                    :class="secondaryClass"
                    title="A mosaic that is not saved (its link keeps it)"
                >
                    <Icon name="heroicons:bolt" size="14" />
                    <span>Quick mosaic</span>
                </NuxtLink>
                <button
                    v-if="store.canSave"
                    type="button"
                    :class="primaryClass"
                    :disabled="creating || store.atLimit"
                    :title="
                        store.atLimit
                            ? `You have ${store.maxPerUser} mosaics: delete one first`
                            : 'Create a saved mosaic'
                    "
                    @click="createNew"
                >
                    <Icon name="heroicons:plus" size="14" />
                    New mosaic
                </button>
            </div>
        </div>

        <!-- Without mosaic:save -->
        <MosaicEmptyState
            v-if="!store.canSave"
            class="min-h-[50vh]"
            @add="router.push(MOSAIC_DRAFT_PATH)"
        />

        <div
            v-else-if="!store.loaded && store.loading"
            class="flex h-[50vh] items-center justify-center"
        >
            <LoadingSpinner label="Loading..." />
        </div>

        <UiErrorAlert v-else-if="!store.loaded && store.error" :message="store.error" />

        <div
            v-else-if="store.mosaics.length === 0"
            class="border-border flex min-h-[50vh] flex-col items-center justify-center rounded-xl
                border border-dashed p-6 text-center"
        >
            <div
                class="bg-lava/10 border-lava/20 mb-3 flex h-12 w-12 items-center justify-center
                    rounded-full border"
            >
                <Icon name="heroicons:squares-2x2" size="22" class="text-lava" />
            </div>
            <h2 class="text-sm font-semibold text-white">No mosaic yet</h2>
            <p class="text-dim mt-1 max-w-md text-xs">
                Create one here, or use "Add to mosaic" on a video, on an A-B loop of the player or
                on a marker. Up to {{ store.maxTiles }} tiles per mosaic, saved on your account.
            </p>
            <button
                type="button"
                :class="[primaryClass, 'mt-4']"
                :disabled="creating"
                @click="createNew"
            >
                <Icon name="heroicons:plus" size="14" />
                New mosaic
            </button>
        </div>

        <div v-else class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
            <MosaicHubCard
                v-for="m in shown"
                :key="m.uuid"
                :mosaic="m"
                :max-tiles="store.maxTiles"
                @rename="store.rename(m, $event)"
                @duplicate="store.duplicate(m)"
                @delete="deleting = m"
            />
        </div>

        <UiConfirmModal
            :visible="!!deleting"
            title="Delete this mosaic?"
            confirm-label="Delete"
            icon="heroicons:trash"
            @close="deleting = null"
            @confirm="confirmDelete"
        >
            <p class="text-dim text-xs">
                <span class="font-semibold text-white">{{ deleting?.name }}</span> and its
                {{ deleting?.tiles.length ?? 0 }} tile(s) will be deleted. The videos and markers
                stay where they are.
            </p>
        </UiConfirmModal>
    </div>
</template>
