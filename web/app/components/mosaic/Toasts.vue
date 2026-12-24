<script setup lang="ts">
// Toasts of the "Add to mosaic" menus (stores/mosaics.ts): "Added to X" with Open, or the
// error; and of the mosaic page (O all, with Undo). Shown above the mobile tab bar like the other toasts.
const store = useMosaicsStore();

const runAction = (id: number, run: () => void) => {
    store.dismissToast(id);
    run();
};
</script>

<template>
    <Teleport to="body">
        <div
            class="pointer-events-none fixed right-4 bottom-[calc(1rem+var(--app-bottom-clear))]
                z-[60] flex w-80 max-w-[calc(100vw-2rem)] flex-col gap-2"
        >
            <TransitionGroup
                enter-from-class="translate-y-2 opacity-0"
                leave-to-class="opacity-0"
                enter-active-class="transition duration-200"
                leave-active-class="transition duration-200"
            >
                <div
                    v-for="t in store.toasts"
                    :key="t.id"
                    class="border-border bg-panel/95 pointer-events-auto flex items-center gap-2.5
                        rounded-lg border px-3 py-2.5 shadow-2xl backdrop-blur-md"
                    role="status"
                >
                    <Icon
                        :name="
                            t.error
                                ? 'heroicons:exclamation-triangle'
                                : t.icon || 'heroicons:squares-plus'
                        "
                        size="15"
                        class="text-lava shrink-0"
                    />
                    <div class="min-w-0 flex-1 truncate text-xs text-white">
                        {{ t.text }}
                        <span v-if="t.name && !t.error" class="font-semibold">{{ t.name }}</span>
                    </div>
                    <NuxtLink
                        v-if="t.to"
                        :to="t.to"
                        class="bg-lava hover:bg-lava-glow shrink-0 rounded-md px-2.5 py-1
                            text-[11px] font-semibold text-white transition-colors"
                        @click="store.dismissToast(t.id)"
                    >
                        Open
                    </NuxtLink>
                    <button
                        v-if="t.action"
                        type="button"
                        class="border-border shrink-0 rounded-md border px-2.5 py-1 text-[11px]
                            font-semibold text-white transition-colors hover:bg-white/10"
                        @click="runAction(t.id, t.action.run)"
                    >
                        {{ t.action.label }}
                    </button>
                    <button
                        class="text-dim shrink-0 hover:text-white"
                        title="Dismiss"
                        @click="store.dismissToast(t.id)"
                    >
                        <Icon name="heroicons:x-mark" size="12" />
                    </button>
                </div>
            </TransitionGroup>
        </div>
    </Teleport>
</template>
