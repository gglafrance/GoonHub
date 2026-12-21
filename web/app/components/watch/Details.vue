<script setup lang="ts">
import type { Scene } from '~/types/scene';
import type { WatchPageData } from '~/composables/useWatchPageData';
import { WATCH_PAGE_DATA_KEY } from '~/composables/useWatchPageData';

const scene = inject<Ref<Scene | null>>('watchScene');
const thumbnailVersion = inject<Ref<number>>('thumbnailVersion');
const detailsRefreshKey = inject<Ref<number>>('detailsRefreshKey');
const perms = useMyPermissions();
const { updateSceneDetails, fetchScene } = useApi();

// Inject centralized watch page data
const watchPageData = inject<WatchPageData>(WATCH_PAGE_DATA_KEY);

const error = ref<string | null>(null);
const saving = ref(false);
const saved = ref(false);
let savedTimeout: ReturnType<typeof setTimeout> | null = null;

// Fetch metadata modal state
const showFetchMetadataModal = ref(false);

// Playlist modal state
const showPlaylistModal = ref(false);

// Delete modal state
const showDeleteModal = ref(false);
const router = useRouter();

// Tag manager ref for reloading
const tagManagerRef = ref<{ reload: () => void } | null>(null);

const canEdit = computed(() => perms.has('scenes:edit'));
const canUsePornDB = computed(() => perms.has('porndb:use'));
const canTrash = computed(() => perms.has('scenes:trash'));

// Loading state for interactions
const interactionsLoading = computed(() => watchPageData?.loading.details ?? true);

// Interactions from centralized data (with fallback for backwards compatibility)
const initialRating = computed(() => watchPageData?.interactions.value?.rating ?? 0);
const initialLiked = computed(() => watchPageData?.interactions.value?.liked ?? false);
const initialJizzedCount = computed(() => watchPageData?.interactions.value?.jizzed_count ?? 0);

// PornDB status from centralized data
const pornDBConfigured = computed(() => watchPageData?.pornDBConfigured.value ?? false);

// Enriched scene with actors/studio for metadata search
const sceneForSearch = computed(() => {
    if (!scene?.value) return null;
    return {
        ...scene.value,
        actors: watchPageData?.actors.value.map((a) => a.name) || [],
        studio: watchPageData?.studio.value?.name || undefined,
    };
});

async function handleMetadataApplied() {
    // Refresh scene data after metadata is applied
    if (scene?.value) {
        try {
            const updated = await fetchScene(scene.value.id);
            if (scene.value) {
                Object.assign(scene.value, updated);
            }
            // Bust thumbnail cache in case it was updated
            if (thumbnailVersion) {
                thumbnailVersion.value = Date.now();
            }
            // Reload tags since metadata apply may have changed them
            tagManagerRef.value?.reload();
            // Refresh centralized data for studio, tags, actors
            await Promise.all([
                watchPageData?.refreshStudio(),
                watchPageData?.refreshTags(),
                watchPageData?.refreshActors(),
            ]);
            // Signal child components (e.g. Actors) to refresh via legacy key
            if (detailsRefreshKey) {
                detailsRefreshKey.value++;
            }
        } catch {
            // Silently fail refresh
        }
    }
}

async function saveTitle(title: string) {
    if (!scene?.value) return;
    await saveDetails(title, scene.value.description || '');
}

async function saveDescription(description: string) {
    if (!scene?.value) return;
    await saveDetails(scene.value.title || '', description);
}

async function saveSourceUrl(sourceUrl: string) {
    if (!scene?.value) return;

    saving.value = true;
    error.value = null;

    try {
        const updated = await updateSceneDetails(
            scene.value.id,
            scene.value.title,
            scene.value.description || '',
            undefined,
            sourceUrl,
        );
        if (scene.value) {
            scene.value.source_url = updated.source_url;
            scene.value.source_site = updated.source_site;
        }
        showSavedIndicator();
    } catch (err: unknown) {
        error.value = err instanceof Error ? err.message : 'Failed to save the source';
    } finally {
        saving.value = false;
    }
}

async function saveReleaseDate(releaseDate: string | null) {
    if (!scene?.value) return;

    saving.value = true;
    error.value = null;

    try {
        const updated = await updateSceneDetails(
            scene.value.id,
            scene.value.title,
            scene.value.description || '',
            releaseDate,
        );
        if (scene.value) {
            scene.value.release_date = updated.release_date;
        }
        showSavedIndicator();
    } catch (err: unknown) {
        error.value = err instanceof Error ? err.message : 'Failed to save release date';
    } finally {
        saving.value = false;
    }
}

async function saveDetails(title: string, description: string) {
    if (!scene?.value) return;

    saving.value = true;
    error.value = null;

    try {
        const updated = await updateSceneDetails(scene.value.id, title, description);
        if (scene.value) {
            scene.value.title = updated.title;
            scene.value.description = updated.description;
        }
        showSavedIndicator();
    } catch (err: unknown) {
        error.value = err instanceof Error ? err.message : 'Failed to save details';
    } finally {
        saving.value = false;
    }
}

function showSavedIndicator() {
    saved.value = true;
    if (savedTimeout) clearTimeout(savedTimeout);
    savedTimeout = setTimeout(() => {
        saved.value = false;
    }, 2000);
}

function handleSceneDeleted() {
    showDeleteModal.value = false;
    router.push('/');
}
</script>

<template>
    <div class="space-y-5">
        <!-- Error -->
        <div
            v-if="error"
            class="border-lava/30 bg-lava/5 flex items-center gap-2 rounded-lg border px-3 py-2"
        >
            <Icon name="heroicons:exclamation-triangle" size="14" class="text-lava" />
            <span class="text-xs text-red-300">{{ error }}</span>
        </div>

        <!-- Top section: Title/Description + Engagement -->
        <div class="flex gap-5">
            <!-- Left: Title & Description card -->
            <div class="border-border/50 bg-surface/30 min-w-0 flex-1 rounded-xl border p-4">
                <div class="space-y-4">
                    <!-- Title -->
                    <WatchDetailsTitleEditor
                        :title="scene?.title || ''"
                        :saved="saved"
                        :readonly="!canEdit"
                        @save="saveTitle"
                    />

                    <!-- Names of the deleted copies (files:view_paths, hidden when none) -->
                    <WatchDetailsAlternativeTitles
                        v-if="scene"
                        :scene-id="scene.id"
                        class="-mt-2"
                    />

                    <!-- Description -->
                    <WatchDetailsDescriptionEditor
                        :description="scene?.description || ''"
                        :readonly="!canEdit"
                        @save="saveDescription"
                    />

                    <!-- Source -->
                    <WatchDetailsSourceEditor
                        :source-url="scene?.source_url || ''"
                        :source-site="scene?.source_site || ''"
                        :readonly="!canEdit"
                        @save="saveSourceUrl"
                    />
                </div>
            </div>

            <!-- Right: Engagement card -->
            <div
                class="border-border/50 bg-surface/30 flex min-h-46 w-36 shrink-0 flex-col
                    items-center justify-center gap-4 rounded-xl border p-4"
            >
                <div class="text-dim text-[10px] font-medium tracking-wider uppercase">
                    Your Rating
                </div>

                <!-- Rating skeleton or content -->
                <div v-if="interactionsLoading" class="flex flex-col items-center gap-2.5">
                    <div class="flex items-center gap-0.75">
                        <div
                            v-for="i in 5"
                            :key="i"
                            class="bg-border/30 h-4.5 w-4.5 animate-pulse rounded"
                        />
                    </div>
                    <div class="bg-border/30 h-3 w-6 animate-pulse rounded" />
                </div>
                <WatchDetailsRatingPanel
                    v-else-if="scene"
                    :scene-id="scene.id"
                    :initial-rating="initialRating"
                />
                <DuelsRankBadge v-if="scene" :id="scene.id" type="scene" />

                <div class="bg-border/50 h-px w-full" />

                <!-- Interactions skeleton or content -->
                <div
                    v-if="interactionsLoading"
                    class="flex w-full items-center justify-center gap-3"
                >
                    <div class="flex flex-col items-center gap-0.5">
                        <div class="bg-border/30 h-4.5 w-4.5 animate-pulse rounded" />
                        <div class="bg-border/30 h-2.5 w-6 animate-pulse rounded" />
                    </div>
                    <div class="flex flex-col items-center gap-0.5">
                        <div class="bg-border/30 h-4.5 w-4.5 animate-pulse rounded" />
                        <div class="bg-border/30 h-2.5 w-6 animate-pulse rounded" />
                    </div>
                </div>
                <WatchDetailsInteractionsBar
                    v-else-if="scene"
                    :scene-id="scene.id"
                    :initial-liked="initialLiked"
                    :initial-jizzed-count="initialJizzedCount"
                />
            </div>
        </div>

        <!-- Metadata row -->
        <div class="flex flex-wrap gap-3">
            <!-- Release Date -->
            <div class="border-border/50 bg-surface/30 w-40 shrink-0 rounded-lg border p-3">
                <WatchDetailsReleaseDateEditor
                    :release-date="scene?.release_date || null"
                    :readonly="!canEdit"
                    @save="saveReleaseDate"
                />
            </div>

            <!-- Studio -->
            <div class="border-border/50 bg-surface/30 min-w-48 flex-1 rounded-lg border p-3">
                <WatchStudio />
            </div>

            <!-- PornDB -->
            <div class="border-border/50 bg-surface/30 w-44 shrink-0 rounded-lg border p-3">
                <div class="space-y-2">
                    <h3 class="text-dim text-[11px] font-medium tracking-wider uppercase">
                        PornDB
                    </h3>
                    <!-- Linked scene -->
                    <a
                        v-if="scene?.porndb_scene_id"
                        :href="`https://theporndb.net/scenes/${scene.porndb_scene_id}`"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="text-lava hover:text-lava-glow inline-flex items-center gap-1.5
                            text-xs transition-colors"
                    >
                        View scene
                        <Icon name="heroicons:arrow-top-right-on-square" size="10" />
                    </a>
                    <p v-else class="text-dim text-xs">Not linked</p>
                    <!-- Fetch/Refresh button -->
                    <button
                        v-if="canUsePornDB && pornDBConfigured"
                        class="hover:border-lava/40 hover:text-lava text-dim flex w-full
                            items-center justify-center gap-2 rounded-md border border-dashed
                            border-white/10 px-2 py-1.5 text-xs transition-colors"
                        @click="showFetchMetadataModal = true"
                    >
                        <Icon name="heroicons:cloud-arrow-down" size="12" />
                        {{ scene?.porndb_scene_id ? 'Refresh' : 'Fetch' }}
                    </button>
                </div>
            </div>
        </div>

        <!-- Tags section -->
        <div class="border-border/50 bg-surface/30 rounded-xl border p-4">
            <WatchDetailsTagManager v-if="scene" ref="tagManagerRef" :scene-id="scene.id" />
        </div>

        <!-- Actors section -->
        <div class="border-border/50 bg-surface/30 rounded-xl border p-4">
            <WatchActors />
        </div>

        <!-- Actions -->
        <div class="flex justify-end gap-2">
            <button
                class="hover:border-lava/40 hover:text-lava text-dim flex items-center gap-2
                    rounded-md border border-dashed border-white/10 px-3 py-1.5 text-xs
                    transition-colors"
                @click="showPlaylistModal = true"
            >
                <Icon name="heroicons:queue-list" size="12" />
                Add to Playlist
            </button>
            <button
                v-if="canTrash"
                class="hover:border-lava/40 hover:text-lava text-dim flex items-center gap-2
                    rounded-md border border-dashed border-white/10 px-3 py-1.5 text-xs
                    transition-colors"
                @click="showDeleteModal = true"
            >
                <Icon name="heroicons:trash" size="12" />
                Delete Scene
            </button>
        </div>
    </div>

    <!-- Playlist Modal -->
    <PlaylistCreateModal
        v-if="scene"
        :visible="showPlaylistModal"
        :prefill-scene-ids="[scene.id]"
        @close="showPlaylistModal = false"
        @created="showPlaylistModal = false"
    />

    <!-- Fetch Scene Metadata Modal -->
    <WatchFetchSceneMetadataModal
        v-if="scene"
        :visible="showFetchMetadataModal"
        :scene="sceneForSearch"
        @close="showFetchMetadataModal = false"
        @applied="handleMetadataApplied"
    />

    <!-- Delete Scene Modal -->
    <WatchSceneDeleteModal
        v-if="scene"
        :visible="showDeleteModal"
        :scene-id="scene.id"
        :scene-title="scene.title"
        @close="showDeleteModal = false"
        @deleted="handleSceneDeleted"
    />
</template>
