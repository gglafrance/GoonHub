<script setup lang="ts" generic="T extends string | number | boolean">
// Segmented control: a few exclusive options side by side.
const model = defineModel<T>({ required: true });
defineProps<{ options: readonly { value: T; label: string; icon?: string }[]; label?: string }>();
</script>

<template>
    <div
        role="radiogroup"
        :aria-label="label"
        class="border-border bg-void flex max-w-full gap-0.5 overflow-x-auto rounded-lg border
            p-0.5"
    >
        <button
            v-for="o in options"
            :key="String(o.value)"
            type="button"
            role="radio"
            :aria-checked="model === o.value"
            class="flex h-7 items-center gap-1.5 rounded-md px-3 text-[13px] font-medium
                whitespace-nowrap transition-colors"
            :class="model === o.value ? 'bg-white/12 text-white' : 'text-dim hover:text-white'"
            @click="model = o.value"
        >
            <Icon v-if="o.icon" :name="o.icon" size="15" />
            {{ o.label }}
        </button>
    </div>
</template>
