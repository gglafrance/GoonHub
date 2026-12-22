<script setup lang="ts">
import type { SettingsPage, SettingsSection } from '~/utils/settingsTabs';

// Pages of a section; they scroll sideways on phones, the current one kept in view.
const props = defineProps<{ section: SettingsSection; page: SettingsPage }>();
const strip = ref<HTMLElement | null>(null);

watch(
    () => props.page,
    async () => {
        await nextTick();
        const box = strip.value;
        const tab = box?.querySelector<HTMLElement>('[aria-current]');
        if (box && tab) box.scrollLeft = tab.offsetLeft - (box.clientWidth - tab.offsetWidth) / 2;
    },
    { immediate: true, flush: 'post' },
);
</script>

<template>
    <nav
        ref="strip"
        :aria-label="section.label"
        class="border-border scrollbar-none relative -mx-4 flex gap-5 overflow-x-auto border-b px-4
            sm:mx-0 sm:px-0"
    >
        <NuxtLink
            v-for="p in section.pages"
            :key="settingsPageKey(p)"
            :to="settingsPageLink(p)"
            :aria-current="p === page ? 'page' : undefined"
            class="border-b-2 py-2.5 text-sm whitespace-nowrap transition-colors"
            :class="
                p === page
                    ? 'border-lava font-medium text-white'
                    : 'text-dim border-transparent hover:text-white'
            "
        >
            {{ p.label }}
        </NuxtLink>
    </nav>
</template>
