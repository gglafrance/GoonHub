<script setup lang="ts">
defineProps<{
    visible: boolean;
    kind: 'actor' | 'studio';
    name: string;
    current: object;
}>();

const emit = defineEmits<{
    close: [];
    apply: [data: Record<string, unknown>];
}>();
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-center justify-center overflow-y-auto bg-black/70
                p-4 backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <div class="glass-panel border-border my-8 w-full max-w-3xl border p-6">
                <PorndbMetadataPicker
                    :kind="kind"
                    :name="name"
                    :current="current"
                    apply-label="Apply Selected"
                    @apply="emit('apply', $event)"
                    @cancel="emit('close')"
                >
                    <template #header="{ selected, back }">
                        <div class="mb-4 flex items-center justify-between">
                            <div class="flex items-center gap-2">
                                <button
                                    v-if="selected"
                                    class="text-dim transition-colors hover:text-white"
                                    @click="back"
                                >
                                    <Icon name="heroicons:arrow-left" size="18" />
                                </button>
                                <h3 class="text-sm font-semibold text-white">
                                    <template v-if="selected">Preview Metadata</template>
                                    <template v-else>
                                        Fetch {{ kind === 'actor' ? 'Actor' : 'Studio' }} Metadata
                                    </template>
                                </h3>
                            </div>
                            <button
                                class="text-dim transition-colors hover:text-white"
                                @click="emit('close')"
                            >
                                <Icon name="heroicons:x-mark" size="18" />
                            </button>
                        </div>
                    </template>
                </PorndbMetadataPicker>
            </div>
        </div>
    </Teleport>
</template>
