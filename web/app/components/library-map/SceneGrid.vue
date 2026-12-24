<script setup lang="ts">
import type { LibraryMapScene } from '~/types/libraryMap';

defineProps<{ scenes: LibraryMapScene[]; showNames: boolean }>();
</script>

<template>
    <div class="grid grid-cols-2 gap-3 sm:grid-cols-[repeat(auto-fill,minmax(13rem,1fr))]">
        <LibraryMapSceneTile
            v-for="entry in scenes"
            :key="`${entry.scene.id}-${entry.watched}`"
            :entry="entry"
            :show-names="showNames"
        />
    </div>
</template>
