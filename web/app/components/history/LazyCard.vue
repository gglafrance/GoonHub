<script setup lang="ts">
// One card of the history grid, shown only near the viewport (useNearViewport). Away from it, a
// placeholder of the exact size of the card takes its place: a card never shown yet is rendered
// once in its layout-only form (SceneCard layoutOnly) to be measured, so the page height and every
// scroll position stay those of the full list (Back and reload restore the same cards).
defineSlots<{
    default: (props: { layoutOnly: boolean }) => unknown;
}>();

const root = ref<HTMLElement | null>(null);
// Height of the card below its thumbnail (the thumbnail follows the card width), null until measured
const contentHeight = ref<number | null>(null);
// Card width at the last measure: rows that wrap can change height with the width
let measuredWidth = 0;

const contentEl = () => root.value?.querySelector<HTMLElement>('.scene-card-content') ?? null;

const measure = () => {
    const el = contentEl();
    if (!el) return;
    contentHeight.value = el.getBoundingClientRect().height;
    measuredWidth = root.value?.getBoundingClientRect().width ?? 0;
};

// A placeholder whose card width changed is measured again (layout-only render)
const near = useNearViewport(root, async (width) => {
    if (near.value || contentHeight.value === null) return;
    if (Math.abs(width - measuredWidth) < 0.5) return;
    contentHeight.value = null;
    await nextTick();
    measure();
});
const showCard = computed(() => near.value || contentHeight.value === null);

// Keep the size up to date while the card is shown (fonts, width or settings changes)
let ro: ResizeObserver | null = null;
const observeContent = () => {
    ro?.disconnect();
    const el = contentEl();
    if (!el || typeof ResizeObserver === 'undefined') return;
    ro ??= new ResizeObserver(measure);
    ro.observe(el);
};

onMounted(() => {
    measure();
    if (near.value) observeContent();
});

watch(near, async (isNear) => {
    if (!isNear) {
        ro?.disconnect();
        return;
    }
    await nextTick();
    observeContent();
});

onBeforeUnmount(() => ro?.disconnect());
</script>

<template>
    <div ref="root" class="grid grid-cols-1">
        <slot v-if="showCard" :layout-only="!near" />
        <div
            v-else
            class="border-border bg-surface overflow-hidden rounded-lg border"
            aria-hidden="true"
        >
            <div class="bg-void aspect-video w-full" />
            <div :style="{ height: `${contentHeight}px` }" />
        </div>
    </div>
</template>
