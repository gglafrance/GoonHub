<script setup lang="ts">
// Filters and sort of the torrent list (state groups, category, tag, tracker, text, linked).
import type { TorrentFilters, TorrentSortKey } from '~/utils/torrentList';

defineProps<{ shown: number }>();

const filters = defineModel<TorrentFilters>('filters', { required: true });
const sortKey = defineModel<TorrentSortKey>('sortKey', { required: true });
const sortDesc = defineModel<boolean>('sortDesc', { required: true });

const store = useTorrentsStore();
const perms = useMyPermissions();
const sortKeys = computed(() =>
    TORRENT_SORT_KEYS.filter((k) => !k.needsSize || perms.has('files:view_size')),
);

function patch(p: Partial<TorrentFilters>) {
    filters.value = { ...filters.value, ...p };
}

// "" in the selects means "any" (null); the value "__none__" means "without"
const NONE = '__none__';
const fromSelect = (v: string): string | null => (v === '' ? null : v === NONE ? '' : v);
const toSelect = (v: string | null): string => (v === null ? '' : v === '' ? NONE : v);

const select =
    'border-border bg-surface focus:border-lava/40 rounded-md border px-2 py-1 text-xs text-white outline-none';
</script>

<template>
    <div class="mb-3 space-y-2">
        <div class="flex gap-1 overflow-x-auto pb-1">
            <button
                v-for="s in TORRENT_FILTER_STATES"
                :key="s.id"
                type="button"
                class="shrink-0 rounded-full border px-2.5 py-0.5 text-[11px] transition-colors"
                :class="
                    filters.state === s.id
                        ? 'border-lava/40 bg-lava/10 text-lava'
                        : 'border-border text-dim hover:text-white'
                "
                @click="patch({ state: s.id })"
            >
                {{ s.label }}
            </button>
        </div>
        <div class="flex flex-wrap items-center gap-2">
            <input
                :value="filters.text"
                type="search"
                placeholder="Filter by name, hash, tag"
                :class="[select, 'min-w-48 flex-1']"
                @input="patch({ text: ($event.target as HTMLInputElement).value })"
            />
            <select
                :value="toSelect(filters.category)"
                :class="select"
                aria-label="Category"
                @change="
                    patch({ category: fromSelect(($event.target as HTMLSelectElement).value) })
                "
            >
                <option value="">Any category</option>
                <option :value="NONE">No category</option>
                <option v-for="c in store.categories" :key="c.name" :value="c.name">
                    {{ c.name }}
                </option>
            </select>
            <select
                :value="toSelect(filters.tag)"
                :class="select"
                aria-label="Tag"
                @change="patch({ tag: fromSelect(($event.target as HTMLSelectElement).value) })"
            >
                <option value="">Any tag</option>
                <option :value="NONE">No tag</option>
                <option v-for="t in store.tags" :key="t" :value="t">{{ t }}</option>
            </select>
            <select
                :value="filters.tracker ?? ''"
                :class="select"
                aria-label="Tracker"
                @change="patch({ tracker: ($event.target as HTMLSelectElement).value || null })"
            >
                <option value="">Any tracker</option>
                <option v-for="t in store.trackers" :key="t" :value="t">{{ t }}</option>
            </select>
            <select
                :value="filters.link"
                :class="select"
                aria-label="Library link"
                @change="
                    patch({
                        link: ($event.target as HTMLSelectElement).value as TorrentFilters['link'],
                    })
                "
            >
                <option value="all">Linked or not</option>
                <option value="linked">Fully linked</option>
                <option value="partial">Partly linked</option>
                <option value="unlinked">Not linked</option>
            </select>
            <div class="flex items-center gap-1">
                <select v-model="sortKey" :class="select" aria-label="Sort">
                    <option v-for="k in sortKeys" :key="k.id" :value="k.id">{{ k.label }}</option>
                </select>
                <button
                    type="button"
                    class="border-border text-dim rounded-md border p-1 hover:text-white"
                    :title="sortDesc ? 'Descending' : 'Ascending'"
                    @click="sortDesc = !sortDesc"
                >
                    <Icon
                        :name="sortDesc ? 'heroicons:bars-arrow-down' : 'heroicons:bars-arrow-up'"
                        size="14"
                    />
                </button>
            </div>
            <label class="text-dim flex items-center gap-1.5 text-[11px]">
                <UiToggle
                    :model-value="store.includeRemoved"
                    @update:model-value="store.setIncludeRemoved"
                />
                Show removed
            </label>
            <span class="text-dim ml-auto text-[11px] tabular-nums">{{ shown }} shown</span>
        </div>
    </div>
</template>
