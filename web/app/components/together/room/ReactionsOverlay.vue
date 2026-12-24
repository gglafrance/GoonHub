<script setup lang="ts">
import type FloatingReactions from '~/components/chat/FloatingReactions.vue';

// Floating reactions over the video for everyone (teleported into the video.js element so
// that they also show in fullscreen).
const props = defineProps<{
    target: HTMLElement | null;
}>();

const { socket } = useInjectedTogetherRoom();
const floating = ref<InstanceType<typeof FloatingReactions> | null>(null);
const off = socket.onReaction((r) => floating.value?.add(r.emote, r.username));
onBeforeUnmount(off);
</script>

<template>
    <Teleport :to="props.target ?? 'body'" :disabled="!props.target">
        <ChatFloatingReactions ref="floating" />
    </Teleport>
</template>
