<script lang="ts">
import type { Component } from 'vue';
import type { HomepageSection, HomepageSectionData } from '~/types/homepage';
import { sectionTypeComponentName } from '~/types/homepage';

// Once per widget type, outside the component: Vue keeps an async component for good, and those
// made in setup kept the page they were made for in memory
const widgetModules = import.meta.glob('./widgets/*.vue');
const widgets = new Map<string, Component | null>();

const widgetOf = (name: string): Component | null => {
    let found = widgets.get(name);
    if (found === undefined) {
        const loader = widgetModules[`./widgets/${name}.vue`];
        found = loader ? defineAsyncComponent(loader as () => Promise<Component>) : null;
        widgets.set(name, found);
    }
    return found;
};
</script>

<script setup lang="ts">
// Renders a widget section with components/homepage/widgets/<PascalType>.vue.
// Widget component contract: props { section, data }, emits refresh (reload the section data).
const props = defineProps<{
    section: HomepageSection;
    data: HomepageSectionData;
}>();

const emit = defineEmits<{
    refresh: [];
}>();

const widget = computed(() => widgetOf(sectionTypeComponentName(props.section.type)));
</script>

<template>
    <component
        :is="widget"
        v-if="widget"
        :section="section"
        :data="data"
        @refresh="emit('refresh')"
    />
    <div
        v-else
        class="border-border text-dim flex h-24 items-center justify-center rounded-lg border
            border-dashed text-xs"
    >
        Widget "{{ section.type }}" is not available yet
    </div>
</template>
