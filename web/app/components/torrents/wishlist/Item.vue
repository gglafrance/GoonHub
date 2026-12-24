<script setup lang="ts">
// One wishlist item, in the look of the search results: thumbnail (mouse wheel: the other
// pictures), title, tracker, category, size, tags when indexed, qBittorrent state (live), note,
// Add, Open on tracker, Details, Remove. Deleted on the tracker: dimmed, no Add.
import type { TrackerWishlistItem } from '~/types/trackerIndex';

const props = defineProps<{ item: TrackerWishlistItem }>();
const emit = defineEmits<{
    details: [item: TrackerWishlistItem];
    remove: [item: TrackerWishlistItem];
    note: [note: string];
}>();

const { formatSize } = useFormatter();
const perms = useMyPermissions();
const flow = useTrackerIndexAdd();
const live = useTrackerClientLive();

const torrent = computed(() => wishlistItemTorrent(props.item));
const gone = computed(() => props.item.status === 'gone');
const client = computed(() => live.clientOf(props.item));
const status = computed(() => (client.value ? trackerClientStatus(client.value) : null));
const tags = computed(() => (props.item.torrent?.tags ?? []).slice(0, 8));
const category = computed(
    () => props.item.torrent?.category_name || props.item.category_name || '',
);
const canAdd = computed(() => perms.has('torrents:add') && !gone.value);
const busy = computed(() => flow.busyKey.value === props.item.key);
const addError = computed(() =>
    flow.error.value?.key === props.item.key ? flow.error.value.text : '',
);

const btn =
    'border-border text-muted flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] hover:text-white disabled:opacity-40';
</script>

<template>
    <li
        class="relative flex gap-3 border-l-2 px-3 py-2"
        :class="[trackerClientRowClass(status) || 'border-transparent', { 'opacity-60': gone }]"
    >
        <TorrentsIndexerThumb
            :images="item.torrent?.images ?? []"
            class="h-20 w-28 cursor-pointer sm:h-24 sm:w-36"
            @click="emit('details', item)"
        />
        <div class="min-w-0 flex-1 space-y-1">
            <div class="flex items-start gap-2">
                <button
                    type="button"
                    class="min-w-0 flex-1 text-left text-xs font-medium break-words text-white
                        hover:underline"
                    @click="emit('details', item)"
                >
                    {{ item.title || item.external_id }}
                </button>
                <span
                    v-if="gone"
                    class="border-lava/40 text-lava shrink-0 rounded-full border px-1.5 text-[10px]"
                >
                    Deleted on {{ item.tracker_name || item.tracker }}
                    <template v-if="item.gone_at">
                        · <UiFormattedDate :datetime="item.gone_at" />
                    </template>
                </span>
                <TorrentsIndexerClientBadge
                    v-if="client && status"
                    :client="client"
                    :status="status"
                />
            </div>
            <p class="text-dim flex flex-wrap items-center gap-x-2 text-[10px]">
                <span class="bg-surface border-border rounded border px-1 text-white/70">
                    {{ item.tracker_name || item.tracker }}
                </span>
                <span v-if="category">{{ category }}</span>
                <span v-if="item.size > 0" class="tabular-nums">{{ formatSize(item.size) }}</span>
                <span v-if="item.torrent" class="tabular-nums" title="Seeders / leechers">
                    {{ item.torrent.seeders }} / {{ item.torrent.leechers }}
                </span>
                <span>wished <NuxtTime :datetime="item.created_at" relative /></span>
            </p>
            <div v-if="tags.length" class="flex flex-wrap gap-1">
                <NuxtLink
                    v-for="tag in tags"
                    :key="tag"
                    :to="{ path: '/torrents/search', query: { tags: tag } }"
                    class="border-border text-muted hover:border-lava/40 hover:text-lava
                        rounded-full border px-1.5 text-[10px]"
                >
                    {{ tag }}
                </NuxtLink>
            </div>
            <TorrentsWishlistNote :id="item.id" :note="item.note" @saved="emit('note', $event)" />
            <div class="flex flex-wrap items-center gap-1.5 pt-0.5">
                <button
                    v-if="canAdd"
                    type="button"
                    class="bg-lava hover:bg-lava-glow flex items-center gap-1 rounded-md px-2.5
                        py-0.5 text-[11px] font-semibold text-white disabled:opacity-40"
                    :disabled="!!flow.busyKey.value"
                    @click="flow.request(torrent)"
                >
                    <Icon
                        :name="busy ? 'svg-spinners:90-ring-with-bg' : 'heroicons:arrow-down-tray'"
                        size="12"
                    />
                    Add
                </button>
                <a
                    v-if="item.details_url"
                    :href="item.details_url"
                    target="_blank"
                    rel="noopener noreferrer"
                    :class="btn"
                >
                    <Icon name="heroicons:arrow-top-right-on-square" size="12" />
                    Open on tracker
                </a>
                <button type="button" :class="btn" @click="emit('details', item)">
                    <Icon name="heroicons:information-circle" size="12" />
                    Details
                </button>
                <button
                    type="button"
                    :class="[btn, 'hover:text-lava']"
                    title="Remove from the wishlist"
                    @click="emit('remove', item)"
                >
                    <Icon name="heroicons:x-mark" size="12" />
                    Remove
                </button>
                <span v-if="addError" class="text-lava text-[11px]">{{ addError }}</span>
            </div>
        </div>
        <TorrentsIndexerClientProgress v-if="client && status" :client="client" :status="status" />
    </li>
</template>
