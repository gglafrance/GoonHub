<script setup lang="ts">
// Filters of the wishlist page: tracker, state, text in the title or the note (client side).
import type { TrackerWishlistItem } from '~/types/trackerIndex';
import type { TrackerWishlistFilter } from '~/utils/trackerWishlist';

const props = defineProps<{ filter: TrackerWishlistFilter; items: TrackerWishlistItem[] }>();

const trackers = computed(() => wishlistTrackers(props.items));
const cls =
    'border-border bg-surface focus:border-lava/40 h-8 rounded-lg border px-2 text-xs text-white outline-none';
</script>

<template>
    <div class="flex flex-wrap items-center gap-2">
        <div class="relative min-w-52 flex-1">
            <Icon
                name="heroicons:magnifying-glass"
                size="13"
                class="text-dim pointer-events-none absolute top-1/2 left-2.5 -translate-y-1/2"
            />
            <input
                v-model="props.filter.text"
                type="search"
                placeholder="Filter by title or note"
                aria-label="Filter by title or note"
                :class="[cls, 'w-full pl-8']"
            />
        </div>
        <select v-model="props.filter.tracker" :class="cls" aria-label="Tracker">
            <option value="" class="bg-panel">All trackers</option>
            <option v-for="t in trackers" :key="t.tracker" :value="t.tracker" class="bg-panel">
                {{ t.name }}
            </option>
        </select>
        <div
            class="border-border bg-surface inline-flex h-8 items-center rounded-lg border p-0.5"
            role="radiogroup"
            aria-label="State"
        >
            <button
                v-for="s in TRACKER_WISHLIST_STATES"
                :key="s.value"
                type="button"
                role="radio"
                :aria-checked="filter.state === s.value"
                class="h-full rounded-md px-2 text-[11px] whitespace-nowrap transition-colors"
                :class="
                    filter.state === s.value
                        ? 'bg-lava/15 text-lava'
                        : 'text-dim hover:bg-white/5 hover:text-white'
                "
                @click="props.filter.state = s.value"
            >
                {{ s.label }}
            </button>
        </div>
    </div>
</template>
