<script setup lang="ts">
/**
 * Dialog of an edit of the selected scenes. Slots: the content, `status` (left of the footer; no
 * footer without it) and `actions` (Cancel and Apply by default).
 */
defineProps<{
    visible: boolean;
    icon: string;
    title: string;
    subtitle?: string;
    /** Fixed height, for a list that scrolls */
    tall?: boolean;
    /** Apply is running */
    busy?: boolean;
}>();

const emit = defineEmits<{
    close: [];
    apply: [];
}>();

const onKeydown = (e: KeyboardEvent) => {
    if (e.key === 'Escape') emit('close');
};
</script>

<template>
    <Teleport to="body">
        <Transition
            enter-active-class="transition duration-200 ease-out"
            enter-from-class="opacity-0"
            enter-to-class="opacity-100"
            leave-active-class="transition duration-150 ease-in"
            leave-from-class="opacity-100"
            leave-to-class="opacity-0"
        >
            <div
                v-if="visible"
                class="fixed inset-0 z-50 flex items-center justify-center bg-black/60
                    backdrop-blur-sm"
                @click.self="emit('close')"
                @keydown="onKeydown"
            >
                <Transition
                    enter-active-class="transition duration-200 ease-out"
                    enter-from-class="scale-95 opacity-0"
                    enter-to-class="scale-100 opacity-100"
                    leave-active-class="transition duration-150 ease-in"
                    leave-from-class="scale-100 opacity-100"
                    leave-to-class="scale-95 opacity-0"
                    appear
                >
                    <div
                        class="border-border bg-panel flex w-full max-w-md flex-col rounded-xl
                            border shadow-2xl"
                        :class="{ 'h-[50dvh]': tall }"
                    >
                        <!-- Header -->
                        <div
                            class="border-border flex shrink-0 items-center justify-between border-b
                                px-4 py-3"
                        >
                            <div class="flex items-center gap-2.5">
                                <div
                                    class="bg-lava/10 flex h-6 w-6 items-center justify-center
                                        rounded-lg"
                                >
                                    <Icon :name="icon" size="13" class="text-lava" />
                                </div>
                                <div>
                                    <h2 class="text-sm font-semibold text-white">{{ title }}</h2>
                                    <p v-if="subtitle" class="text-dim text-[10px] leading-tight">
                                        {{ subtitle }}
                                    </p>
                                </div>
                            </div>
                            <button
                                class="text-dim flex items-center justify-center rounded-lg p-1.5
                                    transition-colors hover:bg-white/5 hover:text-white"
                                @click="emit('close')"
                            >
                                <Icon name="heroicons:x-mark" size="16" />
                            </button>
                        </div>

                        <slot />

                        <!-- Footer -->
                        <div
                            v-if="$slots.status"
                            class="border-border flex shrink-0 items-center justify-between border-t
                                px-4 py-3"
                        >
                            <span class="text-dim text-[11px]">
                                <slot name="status" />
                            </span>
                            <div class="flex items-center gap-2">
                                <slot name="actions">
                                    <button
                                        class="border-border hover:border-border-hover rounded-lg
                                            border px-3 py-1.5 text-xs font-medium text-white
                                            transition-all"
                                        @click="emit('close')"
                                    >
                                        Cancel
                                    </button>
                                    <button
                                        :disabled="busy"
                                        class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5
                                            text-xs font-semibold text-white transition-colors
                                            disabled:opacity-50"
                                        @click="emit('apply')"
                                    >
                                        <span v-if="busy" class="flex items-center gap-1.5">
                                            <Icon name="svg-spinners:90-ring-with-bg" size="12" />
                                            Applying
                                        </span>
                                        <span v-else>Apply</span>
                                    </button>
                                </slot>
                            </div>
                        </div>
                    </div>
                </Transition>
            </div>
        </Transition>
    </Teleport>
</template>
