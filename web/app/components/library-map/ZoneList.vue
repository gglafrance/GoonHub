<script setup lang="ts">
import type { MapTile } from '~/utils/libraryMapTiles';

// The zones as a table: the same places as the map, sortable, for screen readers, keyboards and
// anyone who prefers figures. Sorts the zones loaded (the larger ones come first).
const props = defineProps<{
    tiles: MapTile[];
    showNames: boolean;
    size: 'scenes' | 'duration';
    zoneHeading: string;
}>();

const sort = ref<MapListSort>('size');
const descending = ref(true);
const comparing = computed(() => props.tiles.some((t) => t.comparison));

const rows = computed(() => {
    const byRef = new Map(props.tiles.map((t) => [t.key, t]));
    const zones = props.tiles.flatMap((t) => (t.zone ? [t.zone] : []));
    const sorted = sortMapZones(zones, sort.value, descending.value, props.size, props.showNames);
    // The zones grouped always come last
    return [...sorted.map((z) => byRef.get(z.ref)!), ...props.tiles.filter((t) => !t.zone)];
});

const columns = computed(() => [
    { id: 'name' as const, label: props.zoneHeading, class: 'text-left' },
    {
        id: 'size' as const,
        label: props.size === 'duration' ? 'Duration' : 'Scenes',
        class: 'text-right',
    },
    { id: 'share' as const, label: 'Explored', class: 'text-left' },
    { id: 'unexplored' as const, label: 'Unexplored', class: 'hidden text-right sm:table-cell' },
]);

const sortBy = (id: MapListSort) => {
    if (sort.value === id) descending.value = !descending.value;
    else {
        sort.value = id;
        descending.value = id !== 'name';
    }
};
</script>

<template>
    <div class="border-border overflow-hidden rounded-xl border">
        <table class="w-full table-fixed text-xs">
            <thead class="bg-panel">
                <tr>
                    <th
                        v-for="c in columns"
                        :key="c.id"
                        scope="col"
                        class="px-3 py-2 font-medium"
                        :class="[c.class, c.id === 'name' ? 'w-[40%]' : '']"
                        :aria-sort="
                            sort === c.id ? (descending ? 'descending' : 'ascending') : 'none'
                        "
                    >
                        <button
                            type="button"
                            class="hover:text-white"
                            :class="sort === c.id ? 'text-lava' : 'text-dim'"
                            @click="sortBy(c.id)"
                        >
                            {{ c.label }}
                            <Icon
                                v-if="sort === c.id"
                                :name="descending ? 'heroicons:arrow-down' : 'heroicons:arrow-up'"
                                size="10"
                            />
                        </button>
                    </th>
                    <th
                        v-if="comparing"
                        scope="col"
                        class="text-dim px-3 py-2 text-left font-medium"
                    >
                        With them
                    </th>
                </tr>
            </thead>
            <tbody>
                <tr
                    v-for="tile in rows"
                    :key="tile.key"
                    class="border-border hover:bg-surface border-t"
                >
                    <td class="truncate px-3 py-2">
                        <NuxtLink
                            :to="{ query: tile.query }"
                            class="hover:text-lava font-medium"
                            :class="tile.named ? 'text-white' : 'text-dim'"
                            :aria-label="tile.named ? undefined : tile.description"
                        >
                            {{ tile.label }}
                        </NuxtLink>
                    </td>
                    <template v-if="tile.zone">
                        <td class="text-muted px-3 py-2 text-right font-mono">
                            {{
                                size === 'duration'
                                    ? mapHours(tile.zone.duration)
                                    : formatMapCount(tile.zone.scenes)
                            }}
                        </td>
                        <td class="px-3 py-2">
                            <div class="flex items-center gap-2">
                                <LibraryMapBar :share="tile.share" class="hidden flex-1 sm:block" />
                                <span class="text-muted w-12 shrink-0 text-right font-mono">
                                    {{ formatShare(tile.zone.watched, tile.zone.scenes) }}
                                </span>
                            </div>
                        </td>
                        <td class="text-muted hidden px-3 py-2 text-right font-mono sm:table-cell">
                            {{ formatMapCount(tile.zone.scenes - tile.zone.watched) }}
                        </td>
                        <td v-if="comparing" class="text-muted truncate px-3 py-2">
                            {{ tile.comparison ? COMPARISONS[tile.comparison].label : '' }}
                        </td>
                    </template>
                    <td v-else :colspan="comparing ? 4 : 3" class="text-dim px-3 py-2">
                        {{ tile.detail }}
                    </td>
                </tr>
            </tbody>
        </table>
    </div>
</template>
