<script setup lang="ts">
// Row of option buttons used by the display widget config forms.
defineProps<{
    label: string;
    hint?: string;
    options: { value: string | number; label: string }[];
}>();

const model = defineModel<string | number>({ required: true });
</script>

<template>
    <div>
        <label class="mb-1.5 block text-[13px] font-medium text-white">
            {{ label }}
        </label>
        <div class="flex flex-wrap gap-1.5">
            <button
                v-for="option in options"
                :key="option.value"
                type="button"
                class="h-8 rounded-lg border px-3 text-[13px] font-medium transition-all"
                :class="
                    model === option.value
                        ? 'border-lava/40 bg-lava/10 text-lava'
                        : 'border-border text-dim hover:text-white'
                "
                @click="model = option.value"
            >
                {{ option.label }}
            </button>
        </div>
        <p v-if="hint" class="text-dim mt-1.5 text-xs">{{ hint }}</p>
    </div>
</template>
