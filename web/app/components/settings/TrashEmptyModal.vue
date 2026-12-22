<script setup lang="ts">
defineProps<{
    visible: boolean;
    count: number;
    /** Total size of the trash in bytes, when known */
    size?: number;
    loading: boolean;
}>();

const { formatSize } = useFormatter();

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
                <h3 class="mb-2 text-[15px] font-semibold text-white">Empty the trash?</h3>
                <p class="text-dim mb-4 text-[13px]">
                    This permanently deletes
                    <span class="text-white">{{ count }} scene{{ count === 1 ? '' : 's' }}</span
                    ><span v-if="size"> ({{ formatSize(size) }})</span>. Their video files are
                    deleted from disk and cannot be recovered. Video files on read-only storage
                    paths are kept.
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
                        {{ loading ? 'Deleting...' : 'Empty the trash' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
