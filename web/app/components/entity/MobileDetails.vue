<script setup lang="ts">
/** Collapsible details of an actor or studio page, on phones. */
defineProps<{ label: string }>();

const expanded = defineModel<boolean>('expanded', { required: true });
</script>

<template>
    <div class="sm:hidden">
        <button
            class="border-border bg-surface hover:bg-elevated flex w-full items-center
                justify-between rounded-lg border px-4 py-3 transition-colors"
            @click="expanded = !expanded"
        >
            <span class="text-sm font-medium text-white">{{ label }}</span>
            <Icon
                name="heroicons:chevron-down"
                size="18"
                class="text-dim transition-transform duration-200"
                :class="{ 'rotate-180': expanded }"
            />
        </button>

        <Transition name="collapse">
            <div v-if="expanded" class="mt-3 space-y-3">
                <slot />
            </div>
        </Transition>
    </div>
</template>

<style scoped>
.collapse-enter-active,
.collapse-leave-active {
    transition: all 0.2s ease;
    overflow: hidden;
}
.collapse-enter-from,
.collapse-leave-to {
    opacity: 0;
    transform: translateY(-8px);
}
</style>
