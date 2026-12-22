<script setup lang="ts">
const props = withDefaults(
    defineProps<{
        visible: boolean;
        title?: string;
        description?: string;
    }>(),
    {
        title: 'New preset',
        description: '',
    },
);

const emit = defineEmits<{
    close: [];
    save: [name: string];
}>();

const name = ref('');
const inputRef = ref<HTMLInputElement | null>(null);

watch(
    () => props.visible,
    (val) => {
        if (val) {
            name.value = '';
            nextTick(() => inputRef.value?.focus());
        }
    },
);

function handleSave() {
    if (name.value.trim()) {
        emit('save', name.value.trim());
    }
}

function handleKeydown(e: KeyboardEvent) {
    if (e.key === 'Enter' && name.value.trim()) {
        handleSave();
    } else if (e.key === 'Escape') {
        emit('close');
    }
}
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-60 flex items-center justify-center bg-black/70
                p-4"
            @click.self="$emit('close')"
            @keydown="handleKeydown"
        >
            <div
                role="dialog"
                aria-modal="true"
                class="border-border bg-panel w-full max-w-sm rounded-xl border p-5 shadow-2xl"
            >
                <h3 class="text-base font-semibold text-white">{{ title }}</h3>
                <p class="text-dim mt-1 text-sm">{{ description }}</p>
                <label class="mt-4 block">
                    <span class="mb-1.5 block text-[13px] font-medium text-white">Name</span>
                    <input
                        ref="inputRef"
                        v-model="name"
                        type="text"
                        maxlength="100"
                        class="settings-input w-full"
                    />
                </label>
                <div class="mt-5 flex justify-end gap-2">
                    <button type="button" class="settings-button" @click="$emit('close')">
                        Cancel
                    </button>
                    <button
                        type="button"
                        :disabled="!name.trim()"
                        class="settings-button-primary"
                        @click="handleSave"
                    >
                        Create
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
