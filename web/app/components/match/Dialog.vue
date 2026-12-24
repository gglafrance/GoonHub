<script setup lang="ts">
// Frame of the Swipe Match dialogs: a sheet from the bottom on phones, centered above.
const props = defineProps<{ visible: boolean; title: string; wide?: boolean }>();
const emit = defineEmits<{ close: [] }>();

const onKey = (e: KeyboardEvent) => {
    if (props.visible && e.key === 'Escape') emit('close');
};
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-end justify-center bg-black/60 backdrop-blur-sm
                sm:items-center sm:p-4"
            @click.self="emit('close')"
        >
            <div
                class="border-border bg-panel flex max-h-[90dvh] w-full flex-col rounded-t-2xl
                    border shadow-2xl sm:rounded-xl"
                :class="wide ? 'sm:max-w-lg' : 'sm:max-w-sm'"
                role="dialog"
                aria-modal="true"
                :aria-label="title"
            >
                <header class="flex items-center gap-2 px-5 pt-5 pb-3">
                    <Icon name="heroicons:heart" size="16" class="text-lava" />
                    <h3 class="min-w-0 flex-1 truncate text-sm font-semibold text-white">
                        {{ title }}
                    </h3>
                    <button
                        type="button"
                        class="text-dim hover:text-white"
                        aria-label="Close"
                        @click="emit('close')"
                    >
                        <Icon name="heroicons:x-mark" size="16" />
                    </button>
                </header>
                <div class="min-h-0 flex-1 overflow-y-auto px-5 pb-5">
                    <slot />
                </div>
                <footer
                    v-if="$slots.footer"
                    class="border-border flex items-center gap-2 border-t px-5 py-3
                        pb-[max(0.75rem,env(safe-area-inset-bottom))]"
                >
                    <slot name="footer" />
                </footer>
            </div>
        </div>
    </Teleport>
</template>
