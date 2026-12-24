<script setup lang="ts">
import type { StudioListItem } from '~/types/studio';

useHead({ title: 'Studios' });

useSeoMeta({
    title: 'Studios',
    ogTitle: 'Studios - GoonHub',
    description: 'Browse studios in your scene library',
    ogDescription: 'Browse studios in your scene library',
});

const { fetchStudios } = useApiStudios();
const list = useEntityIndex<StudioListItem>('studio', fetchStudios);
const { items: studios } = list;

definePageMeta({
    middleware: ['auth'],
});
</script>

<template>
    <EntityIndexPage kind="studio" icon="heroicons:building-office-2" :list="list">
        <StudioGrid :studios="studios" />

        <template #dialog="{ close, created }">
            <StudiosEditModal :studio="null" visible @close="close" @created="created" />
        </template>
    </EntityIndexPage>
</template>
