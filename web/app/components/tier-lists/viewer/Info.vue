<script setup lang="ts">
import type { TierListItem } from '~/types/tierLists';

// What the viewer says of the item shown and does with it: its place in the list, its name and
// credits, the user's stars and like, the tier to move it to, its page, the mosaic.
const props = defineProps<{ item: TierListItem; at: number }>();
const emit = defineEmits<{ move: [tier: string]; rate: [stars: number]; like: [] }>();

const { tiers, items, canEdit, list } = useTierListEditorContext();
const { formatMarkerRange } = useFormatter();
const place = computed(() => tierPlace(tiers.value, items.value, props.item.id));
const entity = computed(() => props.item.type === 'actor' || props.item.type === 'studio');
const sources = computed(() => tierItemSources([props.item]));
// The page of the video, where it is now
const link = computed(() => {
    const base = rankedItemLink(props.item);
    return props.item.type === 'scene' && props.at > 5 ? `${base}?t=${Math.floor(props.at)}` : base;
});
const button = `border-border hover:border-border-hover inline-flex h-8 items-center gap-1.5
    rounded-lg border px-2.5 text-xs font-medium transition-colors`;
</script>

<template>
    <div class="space-y-3">
        <div class="flex items-center gap-2 text-xs">
            <TierListsTierChip v-if="place?.tier" :tier="place.tier" />
            <span v-else class="text-muted">Not placed</span>
            <span v-if="place?.tier" class="text-muted tabular-nums">
                <span class="font-semibold text-white">#{{ place.place }}</span> of
                {{ place.of }} &middot; #{{ place.overall }} of {{ place.placed }} overall
            </span>
        </div>

        <div class="flex gap-3">
            <img
                v-if="entity && rankedItemImage(item)"
                :src="rankedItemImage(item)!"
                alt=""
                class="border-border bg-void w-20 shrink-0 self-start rounded-lg border"
                :class="item.type === 'actor' ? 'aspect-3/4 object-cover' : 'object-contain p-1.5'"
            />
            <div class="min-w-0 space-y-1">
                <h2 class="text-base leading-snug font-semibold wrap-anywhere text-white">
                    {{ item.name || 'Untitled' }}
                </h2>
                <p v-if="item.type === 'marker'" class="text-muted text-xs wrap-anywhere">
                    {{ formatMarkerRange(item.start ?? 0, item.end) }} &middot;
                    {{ item.scene_title }}
                </p>
                <p v-if="item.actors?.length" class="text-xs text-white/75">
                    {{ item.actors.join(', ') }}
                </p>
                <p v-if="item.studio" class="text-muted text-xs">{{ item.studio }}</p>
                <p class="text-dim flex flex-wrap gap-x-3 text-[11px] tabular-nums">
                    <span v-if="item.scene_count">{{
                        rankedCount(item.scene_count, 'scene')
                    }}</span>
                    <span v-if="item.views">
                        {{ item.views }} view{{ item.views === 1 ? '' : 's' }}
                    </span>
                    <span v-if="item.reliable && item.rating" title="From your duels">
                        Duel rating {{ item.rating }}
                    </span>
                </p>
            </div>
        </div>

        <div class="flex flex-wrap items-center gap-2">
            <TierListsStars :value="item.stars ?? 0" @rate="emit('rate', $event)" />
            <span v-if="item.type === 'marker'" class="text-dim text-[11px]">for the video</span>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
            <button
                type="button"
                :class="[button, item.liked ? 'text-lava' : 'text-white/80 hover:text-white']"
                :aria-pressed="!!item.liked"
                title="Like (L)"
                @click="emit('like')"
            >
                <Icon :name="item.liked ? 'heroicons:heart-solid' : 'heroicons:heart'" size="15" />
                {{ item.liked ? 'Liked' : 'Like' }}
            </button>
            <WatchLaterToggle
                v-if="item.type === 'scene'"
                :scene-id="item.id"
                variant="bar"
                class="h-8!"
            />
            <WatchLaterToggle
                v-else-if="item.type === 'marker'"
                :marker-id="item.id"
                variant="bar"
                class="h-8!"
            />
            <MosaicAddMenu v-if="sources.length" :sources="sources" />
            <NuxtLink :to="link" :class="button" class="text-white/80 hover:text-white">
                <Icon name="heroicons:arrow-top-right-on-square" size="15" />
                {{ entity ? 'Open the page' : 'Watch page' }}
            </NuxtLink>
        </div>

        <div v-if="canEdit" class="border-border space-y-1.5 border-t pt-3">
            <p class="text-dim text-[11px]">Move to (its letter, or 1 to 9)</p>
            <div class="flex flex-wrap gap-1.5" role="group" aria-label="Move to a tier">
                <button
                    v-for="t in tiers"
                    :key="t.key"
                    type="button"
                    class="h-9 max-w-32 min-w-9 truncate rounded-md px-2.5 text-sm font-bold
                        transition"
                    :class="
                        item.tier === t.key
                            ? 'ring-offset-panel ring-2 ring-white ring-offset-2'
                            : 'opacity-75 hover:opacity-100'
                    "
                    :style="{ backgroundColor: t.color, color: tierTextColor(t.color) }"
                    :aria-pressed="item.tier === t.key"
                    :title="`Move to ${t.name}`"
                    @click="emit('move', t.key)"
                >
                    {{ t.name }}
                </button>
                <button
                    v-if="item.tier"
                    type="button"
                    :class="button"
                    class="h-9! text-white/70 hover:text-white"
                    title="Take back from the tiers (0)"
                    @click="emit('move', '')"
                >
                    Not placed
                </button>
            </div>
        </div>
        <p v-else-if="list && !list.mine" class="text-dim text-[11px]">
            Placed by {{ list.owner.username }}
        </p>
    </div>
</template>
