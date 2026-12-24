<script setup lang="ts">
// Save bar of every settings page, floating at the bottom while something is not saved. Pressing
// it keeps the focus of the field: on phones, losing it brings the tab bar back and moves the bar
// away from the finger.
defineProps<{
    dirty: boolean;
    saving: boolean;
    saved: boolean;
    invalid: string;
    error: string;
}>();
defineEmits<{ save: []; discard: [] }>();
</script>

<template>
    <Transition
        enter-active-class="transition duration-200 ease-out motion-reduce:transition-none"
        enter-from-class="translate-y-3 opacity-0"
        leave-active-class="transition duration-150 ease-in motion-reduce:transition-none"
        leave-to-class="translate-y-3 opacity-0"
    >
        <div
            v-if="dirty || saved"
            class="pointer-events-none fixed inset-x-0 z-40 flex justify-center px-3"
            :style="{ bottom: 'calc(var(--app-bottom-clear, 0px) + 1rem)' }"
        >
            <div
                role="status"
                class="border-border-hover bg-elevated pointer-events-auto flex max-w-full
                    items-center gap-3 rounded-xl border py-2 pr-2 pl-4 text-sm text-white
                    shadow-2xl shadow-black/60"
                @mousedown.prevent
            >
                <template v-if="dirty">
                    <span
                        class="min-w-0 sm:mr-6"
                        :class="error || invalid ? 'text-lava' : 'text-white'"
                    >
                        {{ error || invalid || 'Unsaved changes' }}
                    </span>
                    <button
                        type="button"
                        class="settings-button border-transparent"
                        :disabled="saving"
                        @click="$emit('discard')"
                    >
                        Discard
                    </button>
                    <button
                        type="button"
                        title="Ctrl+S"
                        class="settings-button-primary"
                        :disabled="saving || !!invalid"
                        @click="$emit('save')"
                    >
                        {{ saving ? 'Saving…' : 'Save' }}
                    </button>
                </template>
                <span v-else class="flex h-9 items-center gap-2 pr-2">
                    <Icon name="heroicons:check-circle" size="18" class="text-emerald" />
                    Saved
                </span>
            </div>
        </div>
    </Transition>
</template>
