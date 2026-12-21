<script setup lang="ts">
import type { TierListItem } from '~/types/tierLists';

// An item of a tier list. Editing: drag it (with a finger, tap it first: untouched items let
// the page scroll), click or Space selects it, the keys are handled by the board. Reading: a
// link to its page.
const props = defineProps<{
    item: TierListItem;
    editable: boolean;
    selected: boolean;
    dragged: boolean;
    /** The dragged item would land right before this one */
    dropBefore: boolean;
    focusable: boolean;
}>();
const emit = defineEmits<{ toggle: []; grab: [event: PointerEvent] }>();

const image = computed(() => rankedItemImage(props.item));
const failed = ref(false);
const NuxtLinkComponent = resolveComponent('NuxtLink');
const shape = computed(() => (props.item.type === 'actor' ? 'h-24 w-18' : 'h-16 w-28'));
const title = computed(() => {
    const i = props.item;
    const parts = [i.name || 'Untitled', rankedItemDetail(i)];
    if (i.reliable && i.rating) parts.push(`duel rating ${i.rating}`);
    if (props.editable && i.manual && i.tier) parts.push('placed by hand');
    return parts.filter(Boolean).join(' - ');
});

function onPointerdown(e: PointerEvent) {
    if (!props.editable) return;
    if (e.pointerType !== 'mouse' && !props.selected) return;
    emit('grab', e);
}
</script>

<template>
    <component
        :is="editable ? 'div' : NuxtLinkComponent"
        :to="editable ? undefined : rankedItemLink(item)"
        class="group bg-surface focus-visible:ring-lava relative shrink-0 overflow-hidden rounded-md
            outline-none focus-visible:ring-2"
        :class="[
            shape,
            editable ? 'cursor-grab select-none' : '',
            selected ? 'ring-lava touch-none ring-2' : '',
            dragged ? 'opacity-35' : '',
            dropBefore ? 'shadow-[-4px_0_0_var(--color-lava)]' : '',
        ]"
        :data-tier-item="item.id"
        :data-drop-item="editable ? '' : undefined"
        :title="title"
        :role="editable ? 'option' : undefined"
        :aria-selected="editable ? selected : undefined"
        :aria-label="title"
        :tabindex="editable ? (focusable ? 0 : -1) : undefined"
        @pointerdown="onPointerdown"
        @click="editable && emit('toggle')"
        @dragstart.prevent
    >
        <img
            v-if="image && !failed"
            :src="image"
            alt=""
            loading="lazy"
            draggable="false"
            class="h-full w-full"
            :class="item.type === 'studio' ? 'object-contain p-1' : 'object-cover'"
            @error="failed = true"
        />
        <span v-else class="text-dim flex h-full w-full items-center justify-center pb-3">
            <Icon :name="rankedTypeInfo(item.type).icon" size="18" />
        </span>
        <span
            class="absolute inset-x-0 bottom-0 truncate bg-black/70 px-1 py-px text-[10px]
                text-white/90"
        >
            {{ item.name || 'Untitled' }}
        </span>
        <Icon
            v-if="editable && item.manual && item.tier"
            name="heroicons:map-pin"
            size="11"
            class="absolute top-0.5 right-0.5 text-white drop-shadow-[0_0_2px_black]"
        />
        <span
            v-if="selected"
            class="bg-lava absolute top-0.5 left-0.5 flex h-4 w-4 items-center justify-center
                rounded-full text-white"
        >
            <Icon name="heroicons:check" size="10" />
        </span>
    </component>
</template>
