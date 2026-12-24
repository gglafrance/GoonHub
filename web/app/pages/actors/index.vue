<script setup lang="ts">
import type { ActorListItem } from '~/types/actor';

useHead({ title: 'Actors' });

useSeoMeta({
    title: 'Actors',
    ogTitle: 'Actors - GoonHub',
    description: 'Browse actors in your scene library',
    ogDescription: 'Browse actors in your scene library',
});

const { fetchActors } = useApiActors();
const list = useEntityIndex<ActorListItem>('actor', (page, limit, query, sort) =>
    fetchActors(page, limit, query, sort, genderFilter.value),
);
const { items: actors } = list;

// Gender filter: in the URL (`gender`); without it, the last one used on this device
const genderFilter = useUrlList('gender');
if (!useRoute().query.gender) {
    const stored: unknown = JSON.parse(localStorage.getItem('actorGenderFilter') || '[]');
    if (Array.isArray(stored) && stored.length > 0) genderFilter.value = stored.map(String);
}

const genderOptions = [
    { value: 'Female', label: 'Female' },
    { value: 'Male', label: 'Male' },
    { value: 'Trans', label: 'Trans' },
    { value: 'Non-binary', label: 'Non-binary' },
];

watch(
    genderFilter,
    (val) => {
        localStorage.setItem('actorGenderFilter', JSON.stringify(val));
        list.reloadFromFirstPage();
    },
    { deep: true },
);

definePageMeta({
    middleware: ['auth'],
});
</script>

<template>
    <EntityIndexPage kind="actor" icon="heroicons:user-group" :list="list">
        <template #filters>
            <UiMultiSelect v-model="genderFilter" :options="genderOptions" placeholder="Gender" />
        </template>

        <ActorGrid :actors="actors" />

        <template #dialog="{ close, created }">
            <ActorsEditModal :actor="null" visible @close="close" @created="created" />
        </template>
    </EntityIndexPage>
</template>
