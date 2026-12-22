<script setup lang="ts">
// Asked when a page with unsaved changes is left.
defineProps<{ saving: boolean; invalid: string; error: string }>();
const emit = defineEmits<{ stay: []; discard: []; save: [] }>();
const first = ref<HTMLButtonElement | null>(null);
const onKey = (e: KeyboardEvent) => e.key === 'Escape' && emit('stay');
onMounted(() => {
    first.value?.focus();
    window.addEventListener('keydown', onKey);
});
onUnmounted(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70
                p-4"
            @click.self="emit('stay')"
        >
            <div
                role="alertdialog"
                aria-labelledby="settings-leave-title"
                class="border-border bg-panel w-full max-w-md rounded-xl border p-5 shadow-2xl"
            >
                <h2 id="settings-leave-title" class="text-base font-semibold text-white">
                    Save your changes?
                </h2>
                <p class="text-dim mt-1 text-sm">They are lost if you leave without saving.</p>
                <p v-if="error || invalid" class="text-lava mt-2 text-sm">{{ error || invalid }}</p>
                <div class="mt-5 flex flex-wrap justify-end gap-2">
                    <button
                        type="button"
                        class="settings-button border-transparent sm:mr-auto"
                        @click="emit('stay')"
                    >
                        Stay here
                    </button>
                    <button type="button" class="settings-button" @click="emit('discard')">
                        Don't save
                    </button>
                    <button
                        ref="first"
                        type="button"
                        class="settings-button-primary"
                        :disabled="saving || !!invalid"
                        @click="emit('save')"
                    >
                        {{ saving ? 'Saving…' : 'Save' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
