<script setup lang="ts">
// Frame of the dialogs of the duels and tier lists: title, scrolling body, footer; Escape and a
// click outside close it. A sheet on phones.
withDefaults(defineProps<{ title: string; icon?: string; wide?: boolean }>(), {
    icon: 'heroicons:scale',
    wide: false,
});
const emit = defineEmits<{ close: [] }>();

function onKey(e: KeyboardEvent) {
    if (e.key === 'Escape') emit('close');
}
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            class="fixed inset-0 z-50 flex items-end justify-center bg-black/70 backdrop-blur-sm
                sm:items-center sm:p-4"
            role="dialog"
            aria-modal="true"
            :aria-label="title"
            @click.self="emit('close')"
        >
            <div
                class="border-border bg-panel flex max-h-[90dvh] w-full flex-col rounded-t-xl border
                    shadow-2xl sm:rounded-xl"
                :class="wide ? 'max-w-3xl' : 'max-w-lg'"
            >
                <header class="border-border flex items-center gap-2 border-b px-4 py-3">
                    <Icon :name="icon" size="15" class="text-lava shrink-0" />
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
                <div class="min-h-0 flex-1 overflow-y-auto p-4"><slot /></div>
                <footer
                    v-if="$slots.footer"
                    class="border-border flex flex-wrap items-center justify-end gap-2 border-t px-4
                        py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]"
                >
                    <slot name="footer" />
                </footer>
            </div>
        </div>
    </Teleport>
</template>
