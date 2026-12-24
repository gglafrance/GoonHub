<script setup lang="ts">
import type { Actor } from '~/types/actor';
import type { Scene, SceneListResponse } from '~/types/scene';
import type { LoadedPages, PageLoadPlan } from '~/utils/infinitePages';

const { containerClass } = useContentWidth();
const route = useRoute();
const router = useRouter();
const api = useApi();
const settingsStore = useSettingsStore();

const actor = ref<Actor | null>(null);
const scenes = ref<Scene[]>([]);
const scenesTotal = ref(0);
const scenesRatings = ref<Record<string, number>>({});
// The user's likes, jizz counts and watched scenes, for the card badges
const scenesSidecars = ref(emptyCardSidecars());
const scenesPage = useUrlPagination();
const scenesLimit = computed(() => settingsStore.videosPerPage);
const isLoading = ref(true);
const isLoadingScenes = ref(false);
const error = ref<string | null>(null);
const showEditModal = ref(false);
const showCreateModal = ref(false);
const showFetchModal = ref(false);
const showDeleteModal = ref(false);
const showMergeModal = ref(false);

// Scene selection
const selectMode = ref(false);

// Grid or table (table columns may need fields the loaded scenes lack)
const { isTable } = useSceneListView('actor', () => loadScenes(scenesPage.value));

// Table header sort: the newest-first sort is the empty sort of this page
const onTableSort = (value: string) => {
    scenesSort.value = value === 'created_at_desc' ? '' : value;
};
const scenesRef = toRef(scenes);
const {
    hasSelection,
    selectionCount,
    isSelectingAll,
    allPageScenesSelected,
    toggleSceneSelection,
    selectAllOnPage,
    selectAll,
    dragSelect,
    clearSelection,
    isSceneSelected,
    getSelectedSceneIDs,
} = useSceneSelection(scenesRef);

const allScenesSelected = computed(
    () => scenesTotal.value > 0 && selectionCount.value === scenesTotal.value,
);

const selectAllScenes = async () => {
    if (!actor.value) return;
    isSelectingAll.value = true;
    try {
        const ids = await api.fetchAllActorSceneIDs(
            actorUuid.value,
            actor.value.name,
            urlScenesQuery.value || undefined,
        );
        selectAll(ids);
    } finally {
        isSelectingAll.value = false;
    }
};

// Clear selection when select mode toggled off
watch(selectMode, (on) => {
    if (!on) clearSelection();
});
// A card's hover checkbox turns select mode on, Escape clears the selection
useCardSelectMode(selectMode, hasSelection, clearSelection);

// Tabs: the actor's scenes (default) and the markers of these scenes (?tab=markers)
type ActorTab = 'scenes' | 'markers';
const actorTabs: { id: ActorTab; label: string; icon: string }[] = [
    { id: 'scenes', label: 'Scenes', icon: 'heroicons:film' },
    { id: 'markers', label: 'Markers', icon: 'heroicons:bookmark' },
];
const activeTab = useUrlQueryRef<ActorTab>('tab', 'scenes', (raw) =>
    raw === 'scenes' || raw === 'markers' ? raw : undefined,
);
// The scene selection and its toolbar belong to the scenes tab
watch(activeTab, (tab) => {
    if (tab !== 'scenes') selectMode.value = false;
});

// Count shown on the Markers tab (null until known)
const { fetchAllMarkers } = useApiMarkers();
const markersTotal = ref<number | null>(null);
const loadMarkersTotal = async () => {
    if (!actor.value) return;
    try {
        const res = await fetchAllMarkers(1, 1, 'recent', {
            actor_id: String(actor.value.id),
            live_only: 'true',
        });
        markersTotal.value = res.pagination.total_items;
    } catch {
        markersTotal.value = null;
    }
};
const tabCount = (tab: ActorTab) => (tab === 'scenes' ? scenesTotal.value : markersTotal.value);

const handleBulkComplete = () => {
    clearSelection();
    selectMode.value = false;
    loadScenes(scenesPage.value);
};

// Scene search/sort state, kept in the URL (`q`, `sort`, `seed`, `page`) so that Back from a
// scene, a reload or a shared link show the same scenes in the same order
// A saved default or a link may hold a size sort the user cannot use (files:view_size): the
// page default then (the API answers 403 otherwise and the scenes never load)
const defaultSort = sanitizeSceneSort(settingsStore.sortPreferences?.actor_scenes, hasMyPermission);
const scenesSort = useUrlSort(defaultSort);
if (!sceneSortAllowed(scenesSort.value, hasMyPermission)) scenesSort.value = defaultSort;
const { seed: scenesSeed, reshuffle: drawNewSeed } = useUrlSeed(scenesSort);
const urlScenesQuery = useUrlString('q');
const scenesQuery = ref(urlScenesQuery.value);
let searchDebounceTimer: ReturnType<typeof setTimeout> | null = null;

const allSortOptions = [
    { value: '', label: 'Newest' },
    { value: 'random', label: 'Random' },
    { value: 'created_at_asc', label: 'Oldest' },
    { value: 'title_asc', label: 'Title A-Z' },
    { value: 'title_desc', label: 'Title Z-A' },
    { value: 'duration_asc', label: 'Shortest' },
    { value: 'duration_desc', label: 'Longest' },
    { value: 'size_desc', label: 'Largest' },
    { value: 'size_asc', label: 'Smallest' },
    { value: 'view_count_desc', label: 'Most Viewed' },
    { value: 'view_count_asc', label: 'Least Viewed' },
    { value: 'jizz_count_desc', label: 'Most O' },
    { value: 'jizz_count_asc', label: 'Least O' },
    { value: 'last_jizz_desc', label: 'Last O' },
    { value: 'last_jizz_asc', label: 'Oldest O' },
];

const reshuffle = () => {
    drawNewSeed();
    if (scenesPage.value === 1) loadScenes(1);
    else scenesPage.value = 1;
};

// Rating state
const currentRating = ref(0);
const hoverRating = ref(0);
const isHovering = ref(false);

// Like state
const liked = ref(false);
const likeAnimating = ref(false);

// Mobile admin menu
const showAdminMenu = ref(false);

// Details collapsed state (collapsed by default on mobile)
const detailsExpanded = ref(false);

const pageTitle = computed(() => actor.value?.name || 'Actor');
useHead({ title: pageTitle });

// Dynamic OG metadata
watch(
    actor,
    (a) => {
        if (a) {
            useSeoMeta({
                title: a.name,
                ogTitle: a.name,
                description: `${a.name} - ${a.scene_count} scenes on GoonHub`,
                ogDescription: `${a.name} - ${a.scene_count} scenes on GoonHub`,
                ogImage: a.image_url || undefined,
                ogType: 'profile',
            });
        }
    },
    { immediate: true },
);

const actorUuid = computed(() => route.params.uuid as string);

const perms = useMyPermissions();
// Create, edit and delete: actors:manage; merge: actors:merge; PornDB fetch: both actors:manage
// and porndb:use
const canManage = computed(() => perms.has('actors:manage'));
const canMerge = computed(() => perms.has('actors:merge'));
const canFetch = computed(() => canManage.value && perms.has('porndb:use'));
const hasActions = computed(() => canManage.value || canMerge.value);
// Size sorts need files:view_size
const sortOptions = computed(() => allowedSortOptions(allSortOptions, perms.has));

const displayRating = computed(() => (isHovering.value ? hoverRating.value : currentRating.value));

const loadActor = async () => {
    try {
        isLoading.value = true;
        error.value = null;
        actor.value = await api.fetchActorByUUID(actorUuid.value);
        await Promise.all([loadScenes(scenesPage.value), loadInteractions(), loadMarkersTotal()]);
    } catch (err) {
        error.value = err instanceof Error ? err.message : 'Failed to load actor';
    } finally {
        isLoading.value = false;
    }
};

const loadInteractions = async () => {
    if (!actor.value) return;
    try {
        const res = await api.fetchActorInteractions(actor.value.uuid);
        currentRating.value = res.rating || 0;
        liked.value = res.liked || false;
    } catch {
        // Silently fail for interactions
    }
};

function getStarState(starIndex: number): 'full' | 'half' | 'empty' {
    const rating = displayRating.value;
    if (rating >= starIndex) return 'full';
    if (rating >= starIndex - 0.5) return 'half';
    return 'empty';
}

function onStarHover(starIndex: number, isLeftHalf: boolean) {
    isHovering.value = true;
    hoverRating.value = isLeftHalf ? starIndex - 0.5 : starIndex;
}

function onStarLeave() {
    isHovering.value = false;
    hoverRating.value = 0;
}

async function onStarClick(starIndex: number, isLeftHalf: boolean) {
    if (!actor.value) return;
    const newRating = isLeftHalf ? starIndex - 0.5 : starIndex;

    if (newRating === currentRating.value) {
        // Clicking same rating clears it
        currentRating.value = 0;
        try {
            await api.deleteActorRating(actor.value.uuid);
        } catch {
            currentRating.value = newRating;
        }
    } else {
        const oldRating = currentRating.value;
        currentRating.value = newRating;
        try {
            await api.setActorRating(actor.value.uuid, newRating);
        } catch {
            currentRating.value = oldRating;
        }
    }
}

async function onLikeClick() {
    if (!actor.value) return;
    const wasLiked = liked.value;
    liked.value = !wasLiked;
    likeAnimating.value = true;
    setTimeout(() => {
        likeAnimating.value = false;
    }, 300);

    try {
        const res = await api.toggleActorLike(actor.value.uuid);
        liked.value = res.liked;
    } catch {
        liked.value = wasLiked;
    }
}

// Infinite scroll (user setting): pages in the list and the filters they were loaded with
const loadedPages = ref<LoadedPages>({ first: 0, last: 0 });
const isLoadingMoreScenes = ref(false);
let scenesRequest = 0;

const runScenesPlan = async (plan: PageLoadPlan) => {
    if (!actor.value) return;
    const request = ++scenesRequest;
    const partial = plan.mode !== 'replace';
    try {
        if (partial) isLoadingMoreScenes.value = true;
        else isLoadingScenes.value = true;
        const name = actor.value.name;
        const responses: SceneListResponse[] = await Promise.all(
            plan.pages.map((p) =>
                api.fetchActorScenes(
                    actorUuid.value,
                    p,
                    scenesLimit.value,
                    scenesQuery.value || undefined,
                    scenesSort.value || undefined,
                    name,
                    scenesSort.value === 'random' ? scenesSeed.value : undefined,
                    settingsStore.listFieldsParam,
                ),
            ),
        );
        // A newer load replaced this one
        if (request !== scenesRequest) return;
        scenes.value = mergePageItems(
            scenes.value,
            responses.flatMap((r) => r.data as Scene[]),
            plan.mode,
        );
        scenesTotal.value = responses[responses.length - 1]?.total ?? 0;
        scenesRatings.value = Object.assign(
            partial ? { ...scenesRatings.value } : {},
            ...responses.map((r) => r.ratings ?? {}),
        );
        scenesSidecars.value = mergeCardSidecars(scenesSidecars.value, responses, partial);
        loadedPages.value = commitPageLoad(loadedPages.value, plan);
    } catch {
        // Ignore scene loading errors
    } finally {
        if (request === scenesRequest) {
            isLoadingScenes.value = false;
            isLoadingMoreScenes.value = false;
        }
    }
};

const scenesContext = () =>
    JSON.stringify([
        actorUuid.value,
        scenesQuery.value,
        scenesSort.value,
        scenesSeed.value,
        scenesLimit.value,
    ]);

// Loads a page (appended to the list when it is the next one with infinite scroll)
const loadScenes = (page: number) =>
    runScenesPlan(
        planPageLoad(loadedPages.value, page, settingsStore.infiniteScroll, scenesContext()),
    );

const { keepPositionWhile } = useInfiniteScrollPosition();
const hasMoreScenes = computed(
    () => loadedPages.value.last * scenesLimit.value < scenesTotal.value,
);
// The page watcher loads it: the URL keeps the last loaded page
const loadMoreScenes = () => {
    if (isLoadingScenes.value || isLoadingMoreScenes.value) return;
    scenesPage.value = loadedPages.value.last + 1;
};
const loadPreviousScenes = () =>
    keepPositionWhile(async () => {
        const plan = planPreviousPage(loadedPages.value);
        if (plan) await runScenesPlan(plan);
    });
watch(
    () => settingsStore.infiniteScroll,
    () => loadScenes(scenesPage.value),
);

const onSearchInput = () => {
    if (searchDebounceTimer) clearTimeout(searchDebounceTimer);
    searchDebounceTimer = setTimeout(() => {
        clearSelection();
        urlScenesQuery.value = scenesQuery.value;
        if (scenesPage.value === 1) loadScenes(1);
        else scenesPage.value = 1;
    }, 300);
};

// Browser back/forward, links to this page
watch(urlScenesQuery, (value) => {
    if (value !== scenesQuery.value) {
        scenesQuery.value = value;
        onSearchInput();
    }
});

watch(scenesSort, () => {
    clearSelection();
    if (scenesPage.value === 1) loadScenes(1);
    else scenesPage.value = 1;
});

onMounted(() => {
    loadActor();
});

watch(
    () => route.params.uuid,
    () => {
        loadActor();
    },
);

watch(
    () => scenesPage.value,
    (newPage) => {
        loadScenes(newPage);
    },
);

// Back to the list with its filters, page and scroll position when coming from it
const { backTo } = useNavOrigin();
const goBack = () => backTo('/actors');

const handleActorUpdated = () => {
    showEditModal.value = false;
    loadActor();
};

const handleActorCreated = (newActor: Actor) => {
    showCreateModal.value = false;
    router.push(`/actors/${newActor.uuid}`);
};

const onAliasesUpdated = (aliases: string[]) => {
    if (actor.value) actor.value.aliases = aliases;
};

const handleActorMerged = (targetUuid: string) => {
    showMergeModal.value = false;
    router.push(`/actors/${targetUuid}`);
};

const handleActorDeleted = () => {
    showDeleteModal.value = false;
    router.push('/actors');
};

const handleApplyMetadata = async (data: Record<string, unknown>) => {
    if (!actor.value) return;
    try {
        await api.updateActor(actor.value.id, data);
        showFetchModal.value = false;
        await loadActor();
    } catch (err) {
        error.value = err instanceof Error ? err.message : 'Failed to update actor';
    }
};

const formatAge = (birthday: string) => {
    const birthDate = new Date(birthday);
    const today = new Date();
    let age = today.getFullYear() - birthDate.getFullYear();
    const monthDiff = today.getMonth() - birthDate.getMonth();
    if (monthDiff < 0 || (monthDiff === 0 && today.getDate() < birthDate.getDate())) {
        age--;
    }
    return age;
};

const formatHeight = (cm: number) => {
    const feet = Math.floor(cm / 30.48);
    const inches = Math.round((cm % 30.48) / 2.54);
    return `${feet}'${inches}" (${cm}cm)`;
};

definePageMeta({
    middleware: ['auth'],
});
</script>

<template>
    <div class="min-h-screen px-4 py-6 sm:px-5">
        <div :class="containerClass">
            <!-- Back Button -->
            <button
                class="text-dim hover:text-lava mb-4 flex items-center gap-1 text-sm
                    transition-colors"
                @click="goBack"
            >
                <Icon name="heroicons:arrow-left" size="16" />
                Back to Actors
            </button>

            <!-- Loading State -->
            <div v-if="isLoading" class="flex h-64 items-center justify-center">
                <LoadingSpinner label="Loading actor..." />
            </div>

            <!-- Error State -->
            <ErrorAlert v-else-if="error" :message="error" />

            <!-- Actor Details -->
            <div v-else-if="actor" class="space-y-6">
                <!-- Header Section -->
                <div class="flex flex-col gap-6 sm:flex-row">
                    <!-- Actor Image + Rating -->
                    <div class="flex shrink-0 flex-col items-center gap-3">
                        <div
                            class="bg-surface border-border h-64 w-48 overflow-hidden rounded-lg
                                border"
                        >
                            <img
                                v-if="actor.image_url"
                                :src="actor.image_url"
                                :alt="actor.name"
                                class="h-full w-full object-cover"
                            />
                            <div
                                v-else
                                class="text-dim flex h-full w-full items-center justify-center"
                            >
                                <Icon name="heroicons:user" size="64" />
                            </div>
                        </div>

                        <!-- Rating & Like -->
                        <div class="flex items-center gap-3">
                            <!-- Rating -->
                            <div class="flex flex-col items-center gap-1">
                                <div class="flex items-center gap-[3px]" @mouseleave="onStarLeave">
                                    <div
                                        v-for="star in 5"
                                        :key="star"
                                        class="relative h-[18px] w-[18px] cursor-pointer"
                                    >
                                        <div
                                            class="absolute inset-y-0 left-0 z-10 w-1/2"
                                            @mouseenter="onStarHover(star, true)"
                                            @click="onStarClick(star, true)"
                                        />
                                        <div
                                            class="absolute inset-y-0 right-0 z-10 w-1/2"
                                            @mouseenter="onStarHover(star, false)"
                                            @click="onStarClick(star, false)"
                                        />

                                        <Icon
                                            name="heroicons:star"
                                            size="18"
                                            class="absolute inset-0 transition-all duration-150"
                                            :class="[
                                                isHovering ? 'text-white/30' : 'text-white/15',
                                            ]"
                                        />

                                        <Icon
                                            v-if="getStarState(star) === 'full'"
                                            name="heroicons:star-solid"
                                            size="18"
                                            class="absolute inset-0 transition-all duration-150"
                                            :class="[isHovering ? 'text-lava-glow' : 'text-lava']"
                                        />

                                        <div
                                            v-if="getStarState(star) === 'half'"
                                            class="absolute inset-0 overflow-hidden"
                                            style="width: 50%"
                                        >
                                            <Icon
                                                name="heroicons:star-solid"
                                                size="18"
                                                class="transition-all duration-150"
                                                :class="[
                                                    isHovering ? 'text-lava-glow' : 'text-lava',
                                                ]"
                                            />
                                        </div>
                                    </div>
                                </div>
                                <Transition name="fade" mode="out-in">
                                    <span
                                        v-if="displayRating > 0"
                                        :key="displayRating"
                                        class="text-[11px] font-medium tabular-nums"
                                        :class="[isHovering ? 'text-white/50' : 'text-lava/70']"
                                    >
                                        {{ displayRating.toFixed(1) }}
                                    </span>
                                    <span v-else class="text-[10px] text-white/25">Rate</span>
                                </Transition>
                            </div>

                            <!-- Like button -->
                            <button
                                class="group flex flex-col items-center gap-1 rounded-lg border px-3
                                    py-1.5 transition-all duration-200"
                                :class="[
                                    liked
                                        ? 'border-lava/20 bg-lava/[0.03]'
                                        : `border-border hover:border-border-hover bg-white/[0.02]
                                            hover:bg-white/[0.04]`,
                                ]"
                                @click="onLikeClick"
                            >
                                <div
                                    class="transition-all duration-200"
                                    :class="[
                                        liked
                                            ? 'text-lava'
                                            : 'text-white/20 group-hover:text-white/40',
                                        likeAnimating ? 'scale-125' : 'scale-100',
                                    ]"
                                >
                                    <Icon
                                        :name="liked ? 'heroicons:heart-solid' : 'heroicons:heart'"
                                        size="16"
                                    />
                                </div>
                                <span
                                    class="text-[10px] font-medium transition-colors duration-200"
                                    :class="[
                                        liked
                                            ? 'text-lava/60'
                                            : 'text-white/25 group-hover:text-white/40',
                                    ]"
                                >
                                    {{ liked ? 'Liked' : 'Like' }}
                                </span>
                            </button>
                        </div>
                    </div>

                    <!-- Basic Info -->
                    <div class="flex-1">
                        <div class="flex items-start justify-between gap-3">
                            <div class="min-w-0 flex-1">
                                <h1 class="truncate text-xl font-bold text-white sm:text-2xl">
                                    {{ actor.name }}
                                </h1>
                                <AliasesPanel
                                    kind="actor"
                                    :entity-id="actor.id"
                                    :aliases="actor.aliases || []"
                                    :editable="canManage"
                                    @updated="onAliasesUpdated"
                                />
                                <div class="text-dim mt-1 text-sm">
                                    {{ actor.scene_count }}
                                    {{ actor.scene_count === 1 ? 'scene' : 'scenes' }}
                                </div>
                                <DuelsRankBadge :id="actor.id" type="actor" class="mt-2" />
                                <TorrentsRssFollowButton
                                    class="mt-2 inline-block"
                                    :actor-id="actor.id"
                                    :actor-name="actor.name"
                                />
                                <PmvMakeButton
                                    v-if="(actor.scene_count ?? 0) > 0"
                                    :source="{
                                        kind: 'actor',
                                        actor_id: actor.id,
                                        name: actor.name,
                                    }"
                                    button-class="border-border bg-panel text-dim hover:text-lava
                                        hover:border-lava/50 mt-2 inline-flex items-center gap-1
                                        rounded-lg border px-2.5 py-1 text-xs transition-colors"
                                />
                            </div>

                            <!-- Desktop: Full admin buttons -->
                            <div v-if="hasActions" class="hidden items-center gap-2 sm:flex">
                                <button
                                    v-if="canManage"
                                    class="border-border bg-panel hover:border-lava/50
                                        hover:text-lava text-dim flex items-center gap-1 rounded-lg
                                        border px-3 py-1.5 text-sm transition-colors"
                                    @click="showCreateModal = true"
                                >
                                    <Icon name="heroicons:plus" size="14" />
                                    New
                                </button>
                                <button
                                    v-if="canFetch"
                                    class="border-border bg-panel hover:border-lava/50
                                        hover:text-lava text-dim flex items-center gap-1 rounded-lg
                                        border px-3 py-1.5 text-sm transition-colors"
                                    @click="showFetchModal = true"
                                >
                                    <Icon name="heroicons:cloud-arrow-down" size="14" />
                                    Fetch
                                </button>
                                <button
                                    v-if="canManage"
                                    class="border-border bg-panel hover:border-lava/50
                                        hover:text-lava text-dim flex items-center gap-1 rounded-lg
                                        border px-3 py-1.5 text-sm transition-colors"
                                    @click="showEditModal = true"
                                >
                                    <Icon name="heroicons:pencil" size="14" />
                                    Edit
                                </button>
                                <button
                                    v-if="canMerge"
                                    class="border-border bg-panel hover:border-lava/50
                                        hover:text-lava text-dim flex items-center gap-1 rounded-lg
                                        border px-3 py-1.5 text-sm transition-colors"
                                    title="Merge this actor into another one"
                                    @click="showMergeModal = true"
                                >
                                    <Icon name="heroicons:arrows-pointing-in" size="14" />
                                    Merge into...
                                </button>
                                <button
                                    v-if="canManage"
                                    class="border-border bg-panel text-dim flex items-center gap-1
                                        rounded-lg border px-3 py-1.5 text-sm transition-colors
                                        hover:border-red-500/50 hover:text-red-500"
                                    @click="showDeleteModal = true"
                                >
                                    <Icon name="heroicons:trash" size="14" />
                                    Delete
                                </button>
                            </div>

                            <!-- Mobile: Dropdown menu -->
                            <div v-if="hasActions" class="relative sm:hidden">
                                <button
                                    class="border-border bg-panel text-dim flex h-9 w-9 items-center
                                        justify-center rounded-lg border transition-colors
                                        hover:border-white/20 hover:text-white"
                                    @click="showAdminMenu = !showAdminMenu"
                                >
                                    <Icon name="heroicons:ellipsis-vertical" size="18" />
                                </button>

                                <!-- Dropdown -->
                                <Transition name="fade">
                                    <div
                                        v-if="showAdminMenu"
                                        class="border-border bg-surface absolute top-11 right-0 z-20
                                            w-40 rounded-lg border py-1 shadow-xl"
                                    >
                                        <button
                                            v-if="canManage"
                                            class="text-dim flex w-full items-center gap-2 px-3 py-2
                                                text-sm transition-colors hover:bg-white/5
                                                hover:text-white"
                                            @click="
                                                showCreateModal = true;
                                                showAdminMenu = false;
                                            "
                                        >
                                            <Icon name="heroicons:plus" size="16" />
                                            New Actor
                                        </button>
                                        <button
                                            v-if="canFetch"
                                            class="text-dim flex w-full items-center gap-2 px-3 py-2
                                                text-sm transition-colors hover:bg-white/5
                                                hover:text-white"
                                            @click="
                                                showFetchModal = true;
                                                showAdminMenu = false;
                                            "
                                        >
                                            <Icon name="heroicons:cloud-arrow-down" size="16" />
                                            Fetch Metadata
                                        </button>
                                        <button
                                            v-if="canManage"
                                            class="text-dim flex w-full items-center gap-2 px-3 py-2
                                                text-sm transition-colors hover:bg-white/5
                                                hover:text-white"
                                            @click="
                                                showEditModal = true;
                                                showAdminMenu = false;
                                            "
                                        >
                                            <Icon name="heroicons:pencil" size="16" />
                                            Edit
                                        </button>
                                        <button
                                            v-if="canMerge"
                                            class="text-dim flex w-full items-center gap-2 px-3 py-2
                                                text-sm transition-colors hover:bg-white/5
                                                hover:text-white"
                                            @click="
                                                showMergeModal = true;
                                                showAdminMenu = false;
                                            "
                                        >
                                            <Icon name="heroicons:arrows-pointing-in" size="16" />
                                            Merge into...
                                        </button>
                                        <div v-if="canManage" class="border-border my-1 border-t" />
                                        <button
                                            v-if="canManage"
                                            class="flex w-full items-center gap-2 px-3 py-2 text-sm
                                                text-red-400 transition-colors hover:bg-red-500/10"
                                            @click="
                                                showDeleteModal = true;
                                                showAdminMenu = false;
                                            "
                                        >
                                            <Icon name="heroicons:trash" size="16" />
                                            Delete
                                        </button>
                                    </div>
                                </Transition>

                                <!-- Backdrop to close menu -->
                                <div
                                    v-if="showAdminMenu"
                                    class="fixed inset-0 z-10"
                                    @click="showAdminMenu = false"
                                />
                            </div>
                        </div>

                        <!-- Quick Info - Desktop only -->
                        <div class="mt-4 hidden grid-cols-2 gap-3 text-sm sm:grid">
                            <div v-if="actor.nationality">
                                <span class="text-dim">Nationality:</span>
                                <span class="ml-1 text-white">{{ actor.nationality }}</span>
                            </div>
                            <div v-if="actor.birthday">
                                <span class="text-dim">Age:</span>
                                <span class="ml-1 text-white">{{ formatAge(actor.birthday) }}</span>
                            </div>
                            <div v-if="actor.height_cm">
                                <span class="text-dim">Height:</span>
                                <span class="ml-1 text-white">{{
                                    formatHeight(actor.height_cm)
                                }}</span>
                            </div>
                            <div v-if="actor.measurements">
                                <span class="text-dim">Measurements:</span>
                                <span class="ml-1 text-white">{{ actor.measurements }}</span>
                            </div>
                            <div v-if="actor.hair_color">
                                <span class="text-dim">Hair:</span>
                                <span class="ml-1 text-white">{{ actor.hair_color }}</span>
                            </div>
                            <div v-if="actor.eye_color">
                                <span class="text-dim">Eyes:</span>
                                <span class="ml-1 text-white">{{ actor.eye_color }}</span>
                            </div>
                        </div>
                    </div>
                </div>

                <!-- Mobile: Collapsible Details Section -->
                <div class="sm:hidden">
                    <button
                        class="border-border bg-surface hover:bg-elevated flex w-full items-center
                            justify-between rounded-lg border px-4 py-3 transition-colors"
                        @click="detailsExpanded = !detailsExpanded"
                    >
                        <span class="text-sm font-medium text-white">Actor Details</span>
                        <Icon
                            name="heroicons:chevron-down"
                            size="18"
                            class="text-dim transition-transform duration-200"
                            :class="{ 'rotate-180': detailsExpanded }"
                        />
                    </button>

                    <Transition name="collapse">
                        <div v-if="detailsExpanded" class="mt-3 space-y-3">
                            <!-- Quick Info (mobile) -->
                            <div class="border-border bg-surface rounded-lg border p-4">
                                <h3 class="mb-3 text-xs font-semibold text-white uppercase">
                                    Quick Info
                                </h3>
                                <dl class="grid grid-cols-2 gap-2 text-sm">
                                    <div v-if="actor.nationality">
                                        <dt class="text-dim text-[11px]">Nationality</dt>
                                        <dd class="text-white">{{ actor.nationality }}</dd>
                                    </div>
                                    <div v-if="actor.birthday">
                                        <dt class="text-dim text-[11px]">Age</dt>
                                        <dd class="text-white">{{ formatAge(actor.birthday) }}</dd>
                                    </div>
                                    <div v-if="actor.height_cm">
                                        <dt class="text-dim text-[11px]">Height</dt>
                                        <dd class="text-white">
                                            {{ formatHeight(actor.height_cm) }}
                                        </dd>
                                    </div>
                                    <div v-if="actor.measurements">
                                        <dt class="text-dim text-[11px]">Measurements</dt>
                                        <dd class="text-white">{{ actor.measurements }}</dd>
                                    </div>
                                    <div v-if="actor.hair_color">
                                        <dt class="text-dim text-[11px]">Hair</dt>
                                        <dd class="text-white">{{ actor.hair_color }}</dd>
                                    </div>
                                    <div v-if="actor.eye_color">
                                        <dt class="text-dim text-[11px]">Eyes</dt>
                                        <dd class="text-white">{{ actor.eye_color }}</dd>
                                    </div>
                                </dl>
                            </div>

                            <!-- Demographics (mobile) -->
                            <div
                                v-if="
                                    actor.birthplace ||
                                    actor.ethnicity ||
                                    actor.astrology ||
                                    actor.birthday
                                "
                                class="border-border bg-surface rounded-lg border p-4"
                            >
                                <h3 class="mb-3 text-xs font-semibold text-white uppercase">
                                    Demographics
                                </h3>
                                <dl class="space-y-2 text-sm">
                                    <div v-if="actor.birthday" class="flex justify-between">
                                        <dt class="text-dim">Birthday</dt>
                                        <dd class="text-white">
                                            <UiFormattedDate :datetime="actor.birthday" utc />
                                        </dd>
                                    </div>
                                    <div v-if="actor.birthplace" class="flex justify-between">
                                        <dt class="text-dim">Birthplace</dt>
                                        <dd class="text-white">{{ actor.birthplace }}</dd>
                                    </div>
                                    <div v-if="actor.ethnicity" class="flex justify-between">
                                        <dt class="text-dim">Ethnicity</dt>
                                        <dd class="text-white">{{ actor.ethnicity }}</dd>
                                    </div>
                                    <div v-if="actor.astrology" class="flex justify-between">
                                        <dt class="text-dim">Astrology</dt>
                                        <dd class="text-white">{{ actor.astrology }}</dd>
                                    </div>
                                </dl>
                            </div>

                            <!-- Career Info (mobile) -->
                            <div
                                v-if="actor.career_start_year || actor.career_end_year"
                                class="border-border bg-surface rounded-lg border p-4"
                            >
                                <h3 class="mb-3 text-xs font-semibold text-white uppercase">
                                    Career
                                </h3>
                                <dl class="space-y-2 text-sm">
                                    <div
                                        v-if="actor.career_start_year"
                                        class="flex justify-between"
                                    >
                                        <dt class="text-dim">Career Start</dt>
                                        <dd class="text-white">{{ actor.career_start_year }}</dd>
                                    </div>
                                    <div v-if="actor.career_end_year" class="flex justify-between">
                                        <dt class="text-dim">Career End</dt>
                                        <dd class="text-white">{{ actor.career_end_year }}</dd>
                                    </div>
                                </dl>
                            </div>

                            <!-- Physical Attributes (mobile) -->
                            <div
                                v-if="
                                    actor.weight_kg ||
                                    actor.cupsize ||
                                    actor.fake_boobs ||
                                    actor.same_sex_only
                                "
                                class="border-border bg-surface rounded-lg border p-4"
                            >
                                <h3 class="mb-3 text-xs font-semibold text-white uppercase">
                                    Physical
                                </h3>
                                <dl class="space-y-2 text-sm">
                                    <div v-if="actor.weight_kg" class="flex justify-between">
                                        <dt class="text-dim">Weight</dt>
                                        <dd class="text-white">{{ actor.weight_kg }} kg</dd>
                                    </div>
                                    <div v-if="actor.cupsize" class="flex justify-between">
                                        <dt class="text-dim">Cup Size</dt>
                                        <dd class="text-white">{{ actor.cupsize }}</dd>
                                    </div>
                                    <div v-if="actor.fake_boobs" class="flex justify-between">
                                        <dt class="text-dim">Enhanced</dt>
                                        <dd class="text-white">Yes</dd>
                                    </div>
                                    <div v-if="actor.same_sex_only" class="flex justify-between">
                                        <dt class="text-dim">Same-sex Only</dt>
                                        <dd class="text-white">Yes</dd>
                                    </div>
                                </dl>
                            </div>

                            <!-- Body Modifications (mobile) -->
                            <div
                                v-if="actor.tattoos || actor.piercings"
                                class="border-border bg-surface rounded-lg border p-4"
                            >
                                <h3 class="mb-3 text-xs font-semibold text-white uppercase">
                                    Modifications
                                </h3>
                                <dl class="space-y-2 text-sm">
                                    <div v-if="actor.tattoos">
                                        <dt class="text-dim mb-1">Tattoos</dt>
                                        <dd class="text-white">{{ actor.tattoos }}</dd>
                                    </div>
                                    <div v-if="actor.piercings">
                                        <dt class="text-dim mb-1">Piercings</dt>
                                        <dd class="text-white">{{ actor.piercings }}</dd>
                                    </div>
                                </dl>
                            </div>
                        </div>
                    </Transition>
                </div>

                <!-- Desktop: Detailed Info Sections (unchanged) -->
                <div class="hidden gap-6 sm:grid md:grid-cols-2">
                    <!-- Demographics -->
                    <div
                        v-if="
                            actor.birthplace || actor.ethnicity || actor.astrology || actor.birthday
                        "
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-sm font-semibold text-white uppercase">
                            Demographics
                        </h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.birthday" class="flex justify-between">
                                <dt class="text-dim">Birthday</dt>
                                <dd class="text-white">
                                    <UiFormattedDate :datetime="actor.birthday" utc />
                                </dd>
                            </div>
                            <div v-if="actor.birthplace" class="flex justify-between">
                                <dt class="text-dim">Birthplace</dt>
                                <dd class="text-white">{{ actor.birthplace }}</dd>
                            </div>
                            <div v-if="actor.ethnicity" class="flex justify-between">
                                <dt class="text-dim">Ethnicity</dt>
                                <dd class="text-white">{{ actor.ethnicity }}</dd>
                            </div>
                            <div v-if="actor.astrology" class="flex justify-between">
                                <dt class="text-dim">Astrology</dt>
                                <dd class="text-white">{{ actor.astrology }}</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Career Info -->
                    <div
                        v-if="actor.career_start_year || actor.career_end_year"
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-sm font-semibold text-white uppercase">Career</h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.career_start_year" class="flex justify-between">
                                <dt class="text-dim">Career Start</dt>
                                <dd class="text-white">{{ actor.career_start_year }}</dd>
                            </div>
                            <div v-if="actor.career_end_year" class="flex justify-between">
                                <dt class="text-dim">Career End</dt>
                                <dd class="text-white">{{ actor.career_end_year }}</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Physical Attributes -->
                    <div
                        v-if="
                            actor.weight_kg ||
                            actor.cupsize ||
                            actor.fake_boobs ||
                            actor.same_sex_only
                        "
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-sm font-semibold text-white uppercase">
                            Physical Attributes
                        </h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.weight_kg" class="flex justify-between">
                                <dt class="text-dim">Weight</dt>
                                <dd class="text-white">{{ actor.weight_kg }} kg</dd>
                            </div>
                            <div v-if="actor.cupsize" class="flex justify-between">
                                <dt class="text-dim">Cup Size</dt>
                                <dd class="text-white">{{ actor.cupsize }}</dd>
                            </div>
                            <div v-if="actor.fake_boobs" class="flex justify-between">
                                <dt class="text-dim">Enhanced</dt>
                                <dd class="text-white">Yes</dd>
                            </div>
                            <div v-if="actor.same_sex_only" class="flex justify-between">
                                <dt class="text-dim">Same-sex Only</dt>
                                <dd class="text-white">Yes</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Body Modifications -->
                    <div
                        v-if="actor.tattoos || actor.piercings"
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-sm font-semibold text-white uppercase">
                            Body Modifications
                        </h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.tattoos">
                                <dt class="text-dim mb-1">Tattoos</dt>
                                <dd class="text-white">{{ actor.tattoos }}</dd>
                            </div>
                            <div v-if="actor.piercings">
                                <dt class="text-dim mb-1">Piercings</dt>
                                <dd class="text-white">{{ actor.piercings }}</dd>
                            </div>
                        </dl>
                    </div>
                </div>

                <!-- Tabs: scenes and the markers of these scenes -->
                <div>
                    <!-- The border is on the outer box and the scroller overlaps it by 1px, so the
                         active tab underline covers the border -->
                    <div class="border-border mb-4 border-b" role="tablist">
                        <div
                            class="scrollbar-none -mb-px flex gap-1 overflow-x-auto
                                overflow-y-hidden"
                        >
                            <button
                                v-for="tab in actorTabs"
                                :key="tab.id"
                                type="button"
                                role="tab"
                                :aria-selected="activeTab === tab.id"
                                class="flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-2
                                    text-xs font-medium transition-colors"
                                :class="
                                    activeTab === tab.id
                                        ? 'border-lava text-white'
                                        : 'text-dim border-transparent hover:text-white'
                                "
                                @click="activeTab = tab.id"
                            >
                                <Icon
                                    :name="tab.icon"
                                    size="14"
                                    :class="activeTab === tab.id ? 'text-lava' : ''"
                                />
                                {{ tab.label }}
                                <span
                                    v-if="tabCount(tab.id) !== null"
                                    class="rounded-full px-1.5 font-mono text-[10px] leading-4"
                                    :class="
                                        activeTab === tab.id
                                            ? 'bg-lava/15 text-lava'
                                            : 'text-dim bg-white/5'
                                    "
                                >
                                    {{ tabCount(tab.id) }}
                                </span>
                            </button>
                        </div>
                    </div>

                    <ActorsMarkersTab v-if="activeTab === 'markers'" :actor-id="actor.id" />

                    <template v-else>
                        <!-- Search and Sort Controls -->
                        <div class="mb-4 flex flex-row gap-2 sm:items-center sm:gap-3">
                            <!-- Search Input -->
                            <div class="relative flex-1">
                                <Icon
                                    name="heroicons:magnifying-glass"
                                    size="16"
                                    class="text-dim absolute top-1/2 left-3 -translate-y-1/2"
                                />
                                <input
                                    v-model="scenesQuery"
                                    type="text"
                                    placeholder="Search scenes..."
                                    class="border-border bg-surface placeholder:text-dim h-10 w-full
                                        rounded-lg border py-2 pr-3 pl-9 text-sm text-white
                                        transition-colors focus:border-white/20 focus:outline-none"
                                    @input="onSearchInput"
                                />
                            </div>

                            <!-- Sort Dropdown -->
                            <UiSortSelect v-model="scenesSort" :options="sortOptions" />

                            <button
                                v-if="scenesSort === 'random'"
                                class="border-border bg-surface hover:border-lava/40
                                    hover:bg-lava/10 flex h-10 w-10 shrink-0 items-center
                                    justify-center rounded-lg border transition-all"
                                title="Reshuffle"
                                @click="reshuffle()"
                            >
                                <Icon name="heroicons:arrow-path" size="16" class="text-white" />
                            </button>

                            <!-- Select mode toggle -->
                            <SceneSelectionControls
                                :select-mode="selectMode"
                                :has-selection="hasSelection"
                                :is-selecting-all="isSelectingAll"
                                :all-page-scenes-selected="allPageScenesSelected"
                                :all-scenes-selected="allScenesSelected"
                                :total-scenes="scenesTotal"
                                tall
                                hide-actions-mobile
                                @update:select-mode="selectMode = $event"
                                @deselect-all="clearSelection()"
                                @select-page="selectAllOnPage()"
                                @select-all="selectAllScenes()"
                            />

                            <!-- Grid / table -->
                            <SceneTableViewControls page="actor" tall />
                        </div>

                        <div v-if="isLoadingScenes" class="flex h-32 items-center justify-center">
                            <LoadingSpinner label="Loading scenes..." />
                        </div>

                        <div
                            v-else-if="scenes.length === 0"
                            class="border-border flex h-32 flex-col items-center justify-center
                                rounded-xl border border-dashed text-center"
                        >
                            <Icon name="heroicons:film" size="24" class="text-dim" />
                            <p class="text-dim mt-2 text-sm">No scenes found</p>
                        </div>

                        <div v-else>
                            <Pagination
                                v-if="!settingsStore.infiniteScroll"
                                v-model="scenesPage"
                                position="top"
                                :total="scenesTotal"
                                :limit="scenesLimit"
                            />
                            <SceneListLoadPrevious
                                v-else-if="loadedPages.first > 1"
                                :first-page="loadedPages.first"
                                :loading="isLoadingMoreScenes"
                                @load-previous="loadPreviousScenes"
                            />

                            <SceneCollection
                                :scenes="scenes"
                                :ratings="scenesRatings"
                                :likes="scenesSidecars.likes"
                                :jizz-counts="scenesSidecars.jizzCounts"
                                :watched="scenesSidecars.watched"
                                :table="isTable"
                                :select-mode="selectMode"
                                :is-scene-selected="isSceneSelected"
                                :sort="scenesSort"
                                default-sort="created_at_desc"
                                @toggle-selection="toggleSceneSelection"
                                @drag-select="(ids, additive) => dragSelect(ids, additive)"
                                @sort="onTableSort"
                            />
                            <SceneListInfiniteLoader
                                v-if="settingsStore.infiniteScroll"
                                :has-more="hasMoreScenes"
                                :loading="isLoadingMoreScenes"
                                :total="scenesTotal"
                                @load-more="loadMoreScenes"
                            />
                            <Pagination
                                v-else
                                v-model="scenesPage"
                                :total="scenesTotal"
                                :limit="scenesLimit"
                            />
                        </div>

                        <!-- Bulk Toolbar -->
                        <BulkToolbar
                            v-if="hasSelection"
                            :scene-ids="getSelectedSceneIDs()"
                            :selection-count="selectionCount"
                            :scenes="scenes"
                            @clear-selection="clearSelection()"
                            @complete="handleBulkComplete"
                        />
                    </template>
                </div>
            </div>

            <!-- Edit Modal -->
            <ActorsEditModal
                v-if="actor && showEditModal"
                :actor="actor"
                :visible="showEditModal"
                @close="showEditModal = false"
                @updated="handleActorUpdated"
            />

            <!-- Create Modal -->
            <ActorsEditModal
                v-if="showCreateModal"
                :actor="null"
                :visible="showCreateModal"
                @close="showCreateModal = false"
                @created="handleActorCreated"
            />

            <!-- Fetch Metadata Modal -->
            <PorndbFetchMetadataModal
                v-if="showFetchModal && actor"
                :visible="showFetchModal"
                kind="actor"
                :name="actor.name"
                :current="actor"
                @close="showFetchModal = false"
                @apply="handleApplyMetadata"
            />

            <!-- Merge Modal -->
            <MergeEntityModal
                v-if="actor && showMergeModal"
                :visible="showMergeModal"
                kind="actor"
                :source="actor"
                @close="showMergeModal = false"
                @merged="handleActorMerged"
            />

            <!-- Delete Modal -->
            <EntityDeleteModal
                v-if="actor && showDeleteModal"
                :visible="showDeleteModal"
                kind="actor"
                :entity="actor"
                @close="showDeleteModal = false"
                @deleted="handleActorDeleted"
            />
        </div>
    </div>
</template>

<style scoped>
.fade-enter-active,
.fade-leave-active {
    transition: opacity 0.15s ease;
}
.fade-enter-from,
.fade-leave-to {
    opacity: 0;
}

.collapse-enter-active,
.collapse-leave-active {
    transition: all 0.2s ease;
    overflow: hidden;
}
.collapse-enter-from,
.collapse-leave-to {
    opacity: 0;
    transform: translateY(-8px);
}
</style>
