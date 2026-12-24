<script setup lang="ts">
import type { TierListItem } from '~/types/tierLists';
import type { TierCardSize } from '~/utils/tierViewer';

// An item of a tier list: its picture (its clip on hover), its name and what is known of it. A
// click opens the viewer. Editing: the checkbox, Ctrl or Shift and a click, or a long press
// select it; it is dragged from anywhere (with a finger, once selected: the others let the page
// scroll). The keys are handled by the board.
const props = defineProps<{
    item: TierListItem;
    size: TierCardSize;
    editable: boolean;
    selected: boolean;
    /** A click selects instead of opening */
    selecting: boolean;
    dragged: boolean;
    /** Something is being dragged: no clip on hover */
    dragging: boolean;
    /** The dragged item would land right before this one */
    dropBefore: boolean;
    focusable: boolean;
}>();
const emit = defineEmits<{ open: []; toggle: [range: boolean]; grab: [event: PointerEvent] }>();

const { formatDuration, formatMarkerRange } = useFormatter();
const box = computed(() => tierCardBox(props.item));
const entity = computed(() => props.item.type === 'actor' || props.item.type === 'studio');
const name = computed(() => props.item.name || 'Untitled');
const badge = computed(() => {
    const i = props.item;
    if (i.type === 'marker') return formatMarkerRange(i.start ?? 0, i.end);
    return i.duration ? formatDuration(i.duration) : '';
});
const credits = computed(() =>
    [props.item.actors?.join(', '), props.item.studio].filter(Boolean).join(' · '),
);
const label = computed(() => {
    const i = props.item;
    const parts = [name.value, rankedItemDetail(i), credits.value];
    if (i.stars) parts.push(`${i.stars} stars`);
    if (i.reliable && i.rating) parts.push(`duel rating ${i.rating}`);
    if (props.editable && i.manual && i.tier) parts.push('placed by hand');
    if (props.selected) parts.push('selected');
    return parts.filter(Boolean).join(' - ');
});

function onPointerdown(e: PointerEvent) {
    if (!props.editable) return;
    if (e.pointerType !== 'mouse' && !props.selected) return;
    emit('grab', e);
}

// The click that ends a long press does not open the item it just selected
let pressedAt = 0;
const press = useLongPress(() => {
    if (!props.editable || props.selected) return;
    pressedAt = Date.now();
    emit('toggle', false);
    navigator.vibrate?.(15);
}, 420);
const longPressed = () => Date.now() - pressedAt < 800;

function onClick(e: MouseEvent) {
    if (longPressed()) return;
    if (props.editable && (props.selecting || e.shiftKey || e.ctrlKey || e.metaKey)) {
        emit('toggle', e.shiftKey);
    } else emit('open');
}
// The name is a real link (middle click, new tab), a plain click is the one of the card
function onLinkClick(e: MouseEvent) {
    if (e.ctrlKey || e.metaKey || e.shiftKey) e.stopPropagation();
    else e.preventDefault();
}
function onContextmenu(e: Event) {
    if (props.editable && longPressed()) e.preventDefault();
}
</script>

<template>
    <div
        class="group focus-visible:ring-lava bg-surface border-border hover:border-border-hover
            relative flex max-w-full shrink-0 cursor-pointer flex-col overflow-hidden rounded-lg
            border transition-colors outline-none select-none [-webkit-touch-callout:none]
            focus-visible:ring-2"
        :class="[
            selected ? 'ring-lava touch-none ring-2' : '',
            dragged ? 'opacity-35' : '',
            dropBefore ? 'shadow-[-4px_0_0_var(--color-lava)]' : '',
        ]"
        :style="{ width: `calc(var(--tier-h) * ${box.width})` }"
        role="listitem"
        :data-tier-item="item.id"
        :data-drop-item="editable ? '' : undefined"
        :title="size === 'sm' ? label : undefined"
        :aria-label="label"
        :tabindex="focusable ? 0 : -1"
        @pointerdown="onPointerdown"
        @click="onClick"
        @contextmenu="onContextmenu"
        @dragstart.prevent
        v-on="press"
    >
        <div class="relative w-full shrink-0" :style="{ aspectRatio: box.ratio }">
            <!-- The buttons are inside: over them, the clip goes on -->
            <TierListsItemMedia :item="item" :still="dragging">
                <span
                    v-if="badge"
                    class="absolute right-1 bottom-1 rounded bg-black/75 px-1 py-px text-[10px]
                        leading-tight text-white/90 tabular-nums"
                >
                    {{ badge }}
                </span>
                <Icon
                    v-if="editable && item.manual && item.tier"
                    name="heroicons:map-pin-solid"
                    size="11"
                    class="absolute top-1 right-1 text-white drop-shadow-[0_0_2px_black]"
                    title="Placed by hand"
                />
                <button
                    type="button"
                    tabindex="-1"
                    class="hover:bg-lava absolute flex items-center justify-center rounded-full
                        bg-black/65 text-white transition [@media(hover:hover)]:inset-0
                        [@media(hover:hover)]:m-auto [@media(hover:hover)]:opacity-0
                        [@media(hover:hover)]:group-hover:opacity-100 [@media(hover:none)]:bottom-1
                        [@media(hover:none)]:left-1"
                    :class="
                        size === 'sm'
                            ? 'h-6 w-6'
                            : 'h-7 w-7 [@media(hover:hover)]:h-10 [@media(hover:hover)]:w-10'
                    "
                    :aria-label="`Play ${name}`"
                    title="Play"
                    @click.stop="longPressed() || emit('open')"
                >
                    <Icon name="heroicons:play-solid" :size="size === 'sm' ? 11 : 16" />
                </button>
                <button
                    v-if="editable"
                    type="button"
                    tabindex="-1"
                    class="absolute top-0 left-0 p-1 transition-opacity"
                    :class="
                        selecting
                            ? ''
                            : `pointer-events-none opacity-0
                                [@media(hover:hover)]:group-hover:pointer-events-auto
                                [@media(hover:hover)]:group-hover:opacity-100`
                    "
                    :aria-label="selected ? `Deselect ${name}` : `Select ${name}`"
                    :aria-pressed="selected"
                    title="Select (Ctrl or Shift and a click too)"
                    @click.stop="longPressed() || emit('toggle', $event.shiftKey)"
                >
                    <span
                        class="flex h-5 w-5 items-center justify-center rounded border"
                        :class="
                            selected
                                ? 'bg-lava border-lava text-on-lava'
                                : 'border-white/50 bg-black/60 text-white/50'
                        "
                    >
                        <Icon name="heroicons:check" size="12" />
                    </span>
                </button>
            </TierListsItemMedia>
        </div>

        <div class="min-w-0" :class="size === 'sm' ? 'px-1.5 py-1' : 'space-y-0.5 px-2 py-1.5'">
            <NuxtLink
                :to="rankedItemLink(item)"
                tabindex="-1"
                draggable="false"
                class="group-hover:text-lava block font-medium text-white"
                :class="{
                    'truncate text-[10px]': size === 'sm',
                    'line-clamp-2 text-xs leading-snug': size === 'md',
                    'text-sm leading-snug wrap-anywhere': size === 'lg',
                }"
                @click="onLinkClick"
            >
                {{ name }}
            </NuxtLink>
            <template v-if="size !== 'sm'">
                <p v-if="rankedItemDetail(item)" class="text-muted truncate text-[11px]">
                    {{ rankedItemDetail(item) }}
                </p>
                <p
                    v-if="credits"
                    class="text-dim text-[11px]"
                    :class="size === 'md' ? 'truncate' : 'line-clamp-2'"
                >
                    {{ credits }}
                </p>
                <TierListsItemStats :item="item" :views="size === 'lg' || !entity" />
            </template>
        </div>
    </div>
</template>
