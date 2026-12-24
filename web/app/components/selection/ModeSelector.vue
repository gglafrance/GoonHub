<script setup lang="ts" generic="T extends string">
/** Segmented choice of a mode, with the description of the current one. */
defineProps<{
    options: readonly { key: T; label: string; icon: string; desc: string }[];
    disabled?: boolean;
}>();

const mode = defineModel<T>({ required: true });
</script>

<template>
    <div class="bg-surface flex gap-0.5 rounded-lg p-0.5">
        <button
            v-for="m in options"
            :key="m.key"
            :disabled="disabled"
            class="flex flex-1 items-center justify-center gap-1.5 rounded-md py-1.5 text-[11px]
                font-medium transition-all"
            :class="mode === m.key ? 'bg-lava/15 text-lava shadow-sm' : 'text-dim hover:text-white'"
            @click="mode = m.key"
        >
            <Icon :name="m.icon" size="12" />
            {{ m.label }}
        </button>
    </div>
    <p class="text-dim mt-1.5 px-0.5 text-[10px]">
        {{ options.find((m) => m.key === mode)?.desc }}
    </p>
</template>
