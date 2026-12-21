<script setup lang="ts">
// A sharp thumbnail of the explored part of a zone, loaded a few at a time.
const props = defineProps<{ sceneId: number; load: boolean }>();

const { granted, release } = useImageSlot(() => props.load);
const loaded = ref(false);
const failed = ref(false);

const done = (ok: boolean) => {
    loaded.value = ok;
    failed.value = !ok;
    release();
};
</script>

<template>
    <img
        v-if="granted && !failed"
        :src="`/thumbnails/${sceneId}`"
        alt=""
        draggable="false"
        class="h-full min-h-0 w-full min-w-0 object-cover transition-opacity duration-300"
        :class="loaded ? 'opacity-100' : 'opacity-0'"
        @load="done(true)"
        @error="done(false)"
    />
    <div v-else class="bg-elevated h-full w-full" />
</template>
