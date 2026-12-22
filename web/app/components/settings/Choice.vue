<script setup lang="ts" generic="T extends string | number | boolean">
// A choice between a few short options, all visible. With descriptions (`desc`) the options
// become cards under the label.
const model = defineModel<T>({ required: true });
const props = defineProps<{
    label: string;
    hint?: string;
    options: readonly { value: T; label: string; desc?: string; icon?: string }[];
    disabled?: boolean;
}>();
const cards = computed(() => props.options.some((o) => o.desc));
</script>

<template>
    <SettingsRow :label="label" :hint="hint" :stack="cards" :disabled="disabled">
        <template #hint><slot name="hint" /></template>
        <div
            v-if="cards"
            role="radiogroup"
            :aria-label="label"
            class="grid gap-2"
            :class="options.length === 2 ? 'sm:grid-cols-2' : 'sm:grid-cols-3'"
        >
            <button
                v-for="o in options"
                :key="String(o.value)"
                type="button"
                role="radio"
                :aria-checked="model === o.value"
                class="flex items-start gap-2.5 rounded-lg border p-3 text-left transition-colors"
                :class="
                    model === o.value
                        ? 'border-lava/60 bg-lava/8'
                        : 'border-border hover:border-border-hover hover:bg-white/[0.02]'
                "
                @click="model = o.value"
            >
                <span
                    class="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full
                        border"
                    :class="model === o.value ? 'border-lava' : 'border-white/25'"
                >
                    <span v-if="model === o.value" class="bg-lava h-2 w-2 rounded-full" />
                </span>
                <span class="min-w-0">
                    <span class="block text-sm font-medium text-white">{{ o.label }}</span>
                    <span class="text-dim mt-0.5 block text-[13px] leading-snug">{{ o.desc }}</span>
                </span>
            </button>
        </div>
        <UiSegmented v-else v-model="model" :options="options" :label="label" />
    </SettingsRow>
</template>
