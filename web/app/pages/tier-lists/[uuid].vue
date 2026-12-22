<script setup lang="ts">
// A tier list (docs/TIER_LISTS.md): the editor for its owner, read-only for the others.
definePageMeta({ middleware: ['auth'], permissions: ['tier_lists:view'] });

const route = useRoute();
const router = useRouter();
const store = useDuelsStore();
const perms = useMyPermissions();
const api = useApiTierLists();
const duelsApi = useApiDuels();
const editor = useTierListEditor(String(route.params.uuid));
provideTierListEditor(editor);
const { list, items, loading, missing, error, saving, canEdit } = editor;
useHead({ title: () => list.value?.name ?? 'Tier list' });

type Dialog = 'settings' | 'refresh' | 'add' | 'playlist' | 'compare' | 'export' | 'delete';
const dialog = ref<Dialog | null>(null);
const busy = ref(false);

const audience = computed(() => playlistVisibilityOption(list.value?.visibility ?? 'private'));
const placed = computed(() => items.value.filter((i) => i.tier !== '').length);
const canPlaylist = computed(
    () =>
        (list.value?.item_type === 'scene' || list.value?.item_type === 'marker') &&
        perms.has('playlists:create') &&
        placed.value > 0,
);
const subject = computed(() => ({
    kind: 'tier_list' as const,
    uuid: editor.uuid,
    name: list.value?.name ?? '',
}));

async function run(step: () => Promise<unknown>, fallback: string) {
    if (busy.value) return;
    busy.value = true;
    try {
        await step();
    } catch (e) {
        error.value = e instanceof Error ? e.message : fallback;
    } finally {
        busy.value = false;
    }
}
const duplicate = () =>
    run(async () => {
        const copy = await api.duplicateTierList(editor.uuid);
        await router.push(`/tier-lists/${copy.uuid}`);
    }, 'Failed to duplicate');
const remove = () =>
    run(async () => {
        dialog.value = null;
        await api.deleteTierList(editor.uuid);
        await router.push('/tier-lists');
    }, 'Failed to delete');
/** Duels between the items not placed yet, to know where they go. */
const duelTray = () =>
    run(async () => {
        const session = await duelsApi.startSession({
            item_type: list.value!.item_type,
            mode: 'endless',
            pool: { source: 'tier_list', uuid: editor.uuid, scope: 'tray' },
        });
        await router.push(`/duels/${session.uuid}`);
    }, 'Failed to start the duels');

const button = `border-border bg-panel text-dim hover:border-border-hover inline-flex items-center
    gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs font-medium transition-colors hover:text-white
    disabled:opacity-40`;
</script>

<template>
    <div class="mx-auto max-w-7xl px-3 py-5 pb-28 sm:px-5">
        <div v-if="loading" class="flex h-[50vh] items-center justify-center">
            <LoadingSpinner label="Loading..." />
        </div>
        <div v-else-if="missing" class="flex h-[50vh] flex-col items-center justify-center gap-2">
            <p class="text-sm text-white">This tier list is not available</p>
            <NuxtLink to="/tier-lists" class="text-lava text-xs hover:underline">
                All tier lists
            </NuxtLink>
        </div>
        <UiErrorAlert v-else-if="!list" :message="error || 'Failed to load the tier list'" />
        <template v-else>
            <header class="mb-4">
                <div class="flex flex-wrap items-start gap-x-4 gap-y-3">
                    <div class="min-w-0 flex-1 basis-64">
                        <h1 class="text-lg font-semibold wrap-anywhere text-white">
                            {{ list.name }}
                        </h1>
                        <div class="text-dim mt-0.5 flex flex-wrap items-center gap-x-2 text-xs">
                            <span>{{ rankedCount(placed, list.item_type) }}</span>
                            <NuxtLink
                                v-if="!list.mine"
                                :to="`/u/${encodeURIComponent(list.owner.username)}`"
                                class="hover:text-white"
                            >
                                by {{ list.owner.username }}
                            </NuxtLink>
                            <span class="flex items-center gap-1" :title="audience.description">
                                <Icon :name="audience.icon" size="12" /> {{ audience.badge }}
                            </span>
                            <span> updated <NuxtTime :datetime="list.updated_at" relative /> </span>
                            <span v-if="list.mine && list.unavailable">
                                {{ list.unavailable }} not available at the moment
                            </span>
                            <span v-if="saving" class="text-white/60">Saving...</span>
                        </div>
                        <p
                            v-if="list.description"
                            class="mt-2 max-w-3xl text-xs whitespace-pre-line text-white/70"
                        >
                            {{ list.description }}
                        </p>
                    </div>
                    <div class="flex flex-wrap items-center gap-1.5">
                        <template v-if="canEdit">
                            <button type="button" :class="button" @click="dialog = 'add'">
                                <Icon name="heroicons:plus" size="14" /> Add
                            </button>
                            <button type="button" :class="button" @click="dialog = 'refresh'">
                                <Icon name="heroicons:arrow-path" size="14" /> Refresh
                            </button>
                            <button type="button" :class="button" @click="dialog = 'settings'">
                                <Icon name="heroicons:cog-6-tooth" size="14" /> Settings
                            </button>
                        </template>
                        <button type="button" :class="button" @click="dialog = 'compare'">
                            <Icon name="heroicons:arrows-right-left" size="14" /> Compare
                        </button>
                        <button
                            v-if="canPlaylist"
                            type="button"
                            :class="button"
                            @click="dialog = 'playlist'"
                        >
                            <Icon name="heroicons:queue-list" size="14" /> Playlist
                        </button>
                        <button
                            type="button"
                            :class="button"
                            :disabled="!placed"
                            @click="dialog = 'export'"
                        >
                            <Icon name="heroicons:photo" size="14" /> Image
                        </button>
                        <ShareButton :subject="subject" />
                        <button
                            v-if="store.canCreateTierLists"
                            type="button"
                            :class="button"
                            :disabled="busy"
                            @click="duplicate"
                        >
                            <Icon name="heroicons:document-duplicate" size="14" />
                            {{ list.mine ? 'Duplicate' : 'Make my version' }}
                        </button>
                        <button
                            v-if="canEdit"
                            type="button"
                            :class="button"
                            title="Delete"
                            aria-label="Delete"
                            @click="dialog = 'delete'"
                        >
                            <Icon name="heroicons:trash" size="14" />
                        </button>
                    </div>
                </div>
            </header>

            <UiErrorAlert v-if="error" :message="error" class="mb-4" />

            <TierListsBoard>
                <template #tray-actions="{ count }">
                    <button
                        v-if="store.canDuel && count > 1"
                        type="button"
                        class="text-lava flex items-center gap-1 text-xs hover:underline
                            disabled:opacity-50"
                        :disabled="busy"
                        @click="duelTray"
                    >
                        <Icon name="heroicons:scale" size="13" />
                        Duel them
                    </button>
                </template>
            </TierListsBoard>
            <TierListsSelectionBar v-if="canEdit" />

            <TierListsSettingsModal
                v-if="dialog === 'settings'"
                :list="list"
                @close="dialog = null"
            />
            <TierListsRefreshModal
                v-if="dialog === 'refresh'"
                :list="list"
                @close="dialog = null"
                @settings="dialog = 'settings'"
            />
            <TierListsAddItemsModal
                v-if="dialog === 'add'"
                :type="list.item_type"
                @close="dialog = null"
            />
            <TierListsPlaylistModal
                v-if="dialog === 'playlist'"
                :list="list"
                @close="dialog = null"
            />
            <TierListsCompareModal
                v-if="dialog === 'compare'"
                :list="list"
                @close="dialog = null"
            />
            <TierListsExportModal v-if="dialog === 'export'" :list="list" @close="dialog = null" />
            <UiConfirmModal
                :visible="dialog === 'delete'"
                title="Delete this tier list?"
                confirm-label="Delete"
                @close="dialog = null"
                @confirm="remove"
            >
                <p>The list is deleted for good. Your duels and ratings stay.</p>
            </UiConfirmModal>
        </template>
    </div>
</template>
