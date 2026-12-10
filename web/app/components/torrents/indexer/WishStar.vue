<script setup lang="ts">
// Wishlist star of a tracker torrent (useTrackerWishlist: optimistic, shared by the rows and
// the drawer). Does not open the drawer.
import type { TrackerTorrent } from '~/types/trackerIndex';

const props = withDefaults(defineProps<{ torrent: TrackerTorrent; label?: boolean }>(), {
    label: false,
});

const wishlist = useTrackerWishlist();
const wished = computed(() => wishlist.isWished(props.torrent));
const busy = computed(() => wishlist.isBusy(props.torrent.key));
const error = computed(() =>
    wishlist.error.value?.key === props.torrent.key ? wishlist.error.value.text : '',
);
const title = computed(() => {
    if (error.value) return error.value;
    return wished.value ? 'In your wishlist: remove' : 'Add to your wishlist';
});
</script>

<template>
    <button
        type="button"
        class="flex shrink-0 items-center gap-1.5 rounded-md transition-colors disabled:opacity-50"
        :class="[
            label ? 'border-border border px-2.5 py-1 text-xs' : 'p-0.5',
            wished ? 'text-lava' : error ? 'text-lava/60' : 'text-dim hover:text-white',
        ]"
        :title="title"
        :aria-label="title"
        :aria-pressed="wished"
        :disabled="busy"
        @click.stop="wishlist.toggle(torrent)"
        @keydown.enter.stop
    >
        <Icon :name="wished ? 'heroicons:star-solid' : 'heroicons:star'" size="15" />
        <template v-if="label">{{ wished ? 'In wishlist' : 'Wishlist' }}</template>
    </button>
</template>
