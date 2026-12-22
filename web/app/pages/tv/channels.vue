<script setup lang="ts">
// The user's own TV channels (docs/TV_CHANNELS.md), seen by nobody else. Only while the
// administrator allows them.
definePageMeta({ middleware: ['auth'], permissions: ['tv:personal'] });
useHead({ title: 'My channels' });

const tv = useTvStore();
</script>

<template>
    <div class="mx-auto max-w-3xl px-4 py-5 sm:px-6">
        <NuxtLink
            :to="TV_PATH"
            class="text-dim inline-flex items-center gap-1 text-xs hover:text-white"
        >
            <Icon name="heroicons:arrow-left" size="13" />
            TV
        </NuxtLink>
        <template v-if="tv.canPersonal">
            <h1 class="mt-2 text-lg font-semibold text-white">My channels</h1>
            <p class="text-dim mb-4 text-xs">Only you see them, next to the channels of the TV.</p>
            <TvManageManager scope="personal" />
        </template>
        <TvEmpty
            v-else-if="tv.status"
            title="Personal channels are turned off"
            text="This server only has the channels of its administrator."
        />
        <div v-else class="flex justify-center py-24"><LoadingSpinner /></div>
    </div>
</template>
