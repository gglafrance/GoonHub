<script setup lang="ts">
import type { Audience, PrivacyItem, PrivacyOption } from '~/types/social';

// One privacy item: who sees it ("(default)" marks the default of the server).
const model = defineModel<Audience>({ required: true });
const props = defineProps<{ item: PrivacyItem; audiences: PrivacyOption<Audience>[] }>();

const options = computed(() =>
    props.audiences.map((a) => ({
        value: a.value,
        label: a.value === props.item.default ? `${a.label} (default)` : a.label,
    })),
);
</script>

<template>
    <SettingsSelect
        v-model="model"
        :label="item.label"
        :hint="item.description"
        :options="options"
    />
</template>
