<script setup lang="ts">
// The custom lists of the owner in a dialog (create from a preset or scratch, edit the
// criteria, delete). Lists are their own records: they are saved at once, not with the draft;
// the custom list blocks then show their new content.
const props = defineProps<{ visible: boolean }>();
const emit = defineEmits<{ close: [] }>();
const editor = useProfileEditorContext();

async function onSaved() {
    try {
        await editor.refreshState();
    } catch {
        // the lists stay as they were shown
    }
}

function onKey(e: KeyboardEvent) {
    if (props.visible && e.key === 'Escape') emit('close');
}
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-[55] flex items-end justify-center bg-black/60 backdrop-blur-sm
                sm:items-center sm:p-4"
            role="dialog"
            aria-modal="true"
            aria-label="Custom lists"
            @click.self="emit('close')"
        >
            <div
                class="glass-panel max-h-[90vh] w-full max-w-3xl overflow-y-auto rounded-b-none p-4
                    sm:rounded-b-xl"
            >
                <div class="mb-3 flex items-center gap-2">
                    <Icon name="heroicons:queue-list" size="15" class="text-lava" />
                    <h3 class="flex-1 text-sm font-semibold text-white">Custom lists</h3>
                    <button
                        type="button"
                        class="text-dim hover:text-white"
                        aria-label="Close"
                        @click="emit('close')"
                    >
                        <Icon name="heroicons:x-mark" size="16" />
                    </button>
                </div>
                <p class="text-dim mb-3 text-[11px]">
                    Lists are saved as soon as you save them here; place one on your profile with a
                    Custom list block.
                </p>
                <ProfileEditLists :state="editor.state.value" @saved="onSaved" />
            </div>
        </div>
    </Teleport>
</template>
