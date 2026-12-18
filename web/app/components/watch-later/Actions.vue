<script setup lang="ts">
// Action bar of the Watch later page: play all, shuffle, add (search picker), clear.
defineProps<{
    count: number;
    watchedCount: number;
}>();

const emit = defineEmits<{
    playAll: [];
    shuffle: [];
    add: [];
    clearWatched: [];
    clearAll: [];
}>();

const base = `border-border bg-surface text-dim hover:bg-elevated flex items-center gap-1.5
    rounded-lg border px-3 py-2 text-xs font-medium transition-all disabled:cursor-not-allowed
    disabled:opacity-40`;
const secondary = `${base} hover:border-border-hover hover:text-white`;
const danger = `${base} hover:border-lava/30 hover:text-lava`;
</script>

<template>
    <div class="flex flex-wrap gap-2">
        <button
            :disabled="count === 0"
            class="bg-lava hover:bg-lava-glow flex items-center gap-1.5 rounded-lg px-4 py-2 text-xs
                font-semibold text-white transition-all disabled:cursor-not-allowed
                disabled:opacity-40"
            @click="emit('playAll')"
        >
            <Icon name="heroicons:play-solid" size="14" />
            Play All
        </button>
        <button :disabled="count === 0" :class="secondary" @click="emit('shuffle')">
            <Icon name="heroicons:arrows-right-left" size="14" />
            Shuffle
        </button>
        <button :class="secondary" @click="emit('add')">
            <Icon name="heroicons:plus" size="14" />
            Add
        </button>
        <button
            v-if="watchedCount > 0"
            :class="secondary"
            :title="`Remove the ${watchedCount} watched item${watchedCount === 1 ? '' : 's'}`"
            @click="emit('clearWatched')"
        >
            <Icon name="heroicons:check-circle" size="14" />
            Clear watched ({{ watchedCount }})
        </button>
        <button v-if="count > 0" :class="danger" @click="emit('clearAll')">
            <Icon name="heroicons:trash" size="14" />
            Clear all
        </button>
    </div>
</template>
