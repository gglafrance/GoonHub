<script setup lang="ts">
// Live reactions under the player of the room.
const { socket } = useInjectedTogetherRoom();
const react = (emote: string) => socket.send({ t: 'reaction', emote });
</script>

<template>
    <ChatReactionBar :emojis="QUICK_REACTIONS" @react="react" />
</template>
