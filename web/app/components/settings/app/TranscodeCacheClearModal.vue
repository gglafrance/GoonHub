<script setup lang="ts">
defineProps<{
    visible: boolean;
    count: number;
    size: string;
    loading: boolean;
}>();

const emit = defineEmits<{
    close: [];
    confirm: [];
}>();
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70
                p-4"
            @click.self="emit('close')"
        >
            <div class="settings-panel border-border w-full max-w-sm border p-6">
                <h3 class="mb-2 text-[15px] font-semibold text-white">
                    Clear the conversion cache?
                </h3>
                <p class="text-dim mb-4 text-[13px]">
                    Remove
                    <span class="text-white"
                        >{{ count }} cached conversion{{ count === 1 ? '' : 's' }} ({{
                            size
                        }})</span
                    >? Scenes are converted again the next time they are played. Conversions being
                    watched are removed when their viewers leave. Original video files are not
                    touched.
                </p>
                <div class="flex justify-end gap-2">
                    <button
                        :disabled="loading"
                        class="settings-button border-transparent"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        :disabled="loading"
                        class="settings-button-primary bg-red-600 text-white hover:bg-red-500"
                        @click="emit('confirm')"
                    >
                        {{ loading ? 'Clearing...' : 'Clear' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
