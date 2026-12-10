<script setup lang="ts">
// "Saved" next to the search box: the saved searches (click: apply, the star marks the default
// applied when the page opens without a query), "Save current filters...", rename, set or
// unset the default, delete. The one matching the current search is highlighted.
import type { TrackerSavedSearch, TrackerSearchState } from '~/types/trackerIndex';

const props = defineProps<{ state: TrackerSearchState }>();
const emit = defineEmits<{ apply: [query: Record<string, string>] }>();

const saved = useTrackerSavedSearches();
const open = ref(false);
const root = ref<HTMLElement | null>(null);
const modalOpen = ref(false);
const editing = ref<TrackerSavedSearch | null>(null);
const deleting = ref<TrackerSavedSearch | null>(null);
const busyId = ref<number | null>(null);
const error = ref('');

const current = computed(() => trackerMatchingSaved(saved.searches.value, props.state));

onMounted(() => {
    saved.ensureLoaded().catch(() => undefined);
    document.addEventListener('click', onClickOutside);
});
onUnmounted(() => document.removeEventListener('click', onClickOutside));
function onClickOutside(e: MouseEvent) {
    if (root.value && !root.value.contains(e.target as Node)) open.value = false;
}

function apply(s: TrackerSavedSearch) {
    open.value = false;
    emit('apply', trackerQueryFromSaved(s.params));
}

function openModal(s: TrackerSavedSearch | null) {
    editing.value = s;
    modalOpen.value = true;
    open.value = false;
}

async function toggleDefault(s: TrackerSavedSearch) {
    busyId.value = s.id;
    error.value = '';
    try {
        await saved.save({ name: s.name, params: s.params, is_default: !s.is_default }, s.id);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save';
    } finally {
        busyId.value = null;
    }
}

async function remove() {
    const s = deleting.value;
    deleting.value = null;
    if (!s) return;
    error.value = '';
    try {
        await saved.remove(s.id);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to delete';
    }
}

const iconBtn = 'text-dim rounded p-1 hover:bg-white/5 hover:text-white disabled:opacity-40';
</script>

<template>
    <div ref="root" class="relative shrink-0">
        <button
            type="button"
            class="border-border bg-surface flex h-7.5 items-center gap-1.5 rounded-lg border px-2.5
                text-xs"
            :class="open || current ? 'text-lava border-lava/40' : 'text-dim hover:text-white'"
            :aria-expanded="open"
            :title="current ? `Saved search: ${current.name}` : 'Saved searches'"
            @click="open = !open"
        >
            <Icon :name="current ? 'heroicons:bookmark-solid' : 'heroicons:bookmark'" size="13" />
            <span class="max-w-32 truncate">{{ current?.name ?? 'Saved' }}</span>
            <Icon name="heroicons:chevron-down" size="11" />
        </button>
        <div
            v-if="open"
            class="border-border bg-panel/95 fixed inset-x-3 z-40 mt-1 max-h-[70vh] overflow-y-auto
                rounded-xl border p-1.5 shadow-xl backdrop-blur-md sm:absolute sm:inset-x-auto
                sm:top-full sm:right-0 sm:w-80"
        >
            <p v-if="saved.sorted.value.length === 0" class="text-dim px-2 py-2 text-[11px]">
                No saved search yet.
            </p>
            <ul v-else class="space-y-0.5">
                <li
                    v-for="s in saved.sorted.value"
                    :key="s.id"
                    class="flex items-center gap-1 rounded-md pr-1"
                    :class="current?.id === s.id ? 'bg-lava/10' : 'hover:bg-white/5'"
                >
                    <button
                        type="button"
                        :class="iconBtn"
                        :disabled="busyId === s.id"
                        :title="
                            s.is_default ? 'Default: unset' : 'Use as default when I open the page'
                        "
                        @click="toggleDefault(s)"
                    >
                        <Icon
                            :name="s.is_default ? 'heroicons:star-solid' : 'heroicons:star'"
                            size="13"
                            :class="{ 'text-lava': s.is_default }"
                        />
                    </button>
                    <button
                        type="button"
                        class="min-w-0 flex-1 truncate py-1 text-left text-xs"
                        :class="current?.id === s.id ? 'text-lava' : 'text-white/85'"
                        @click="apply(s)"
                    >
                        {{ s.name }}
                    </button>
                    <button type="button" :class="iconBtn" title="Rename" @click="openModal(s)">
                        <Icon name="heroicons:pencil" size="12" />
                    </button>
                    <button
                        type="button"
                        :class="iconBtn"
                        title="Delete"
                        @click="
                            deleting = s;
                            open = false;
                        "
                    >
                        <Icon name="heroicons:trash" size="12" />
                    </button>
                </li>
            </ul>
            <div class="border-border mt-1 border-t pt-1">
                <button
                    type="button"
                    class="text-lava hover:bg-lava/10 flex w-full items-center gap-1.5 rounded-md
                        px-2 py-1.5 text-xs"
                    @click="openModal(null)"
                >
                    <Icon name="heroicons:plus" size="13" />
                    Save current filters...
                </button>
            </div>
            <p v-if="error" class="text-lava px-2 py-1 text-[11px]">{{ error }}</p>
        </div>

        <TorrentsIndexerSavedSaveModal
            :visible="modalOpen"
            :editing="editing"
            :state="state"
            @close="modalOpen = false"
        />
        <UiConfirmModal
            :visible="!!deleting"
            :title="`Delete the saved search ${deleting?.name ?? ''}?`"
            confirm-label="Delete"
            icon="heroicons:trash"
            @close="deleting = null"
            @confirm="remove"
        >
            <p>Only this saved search is deleted.</p>
        </UiConfirmModal>
    </div>
</template>
