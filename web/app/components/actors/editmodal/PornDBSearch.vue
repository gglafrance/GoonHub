<script setup lang="ts">
defineProps<{
    actorName: string;
    form: object;
}>();

const emit = defineEmits<{
    apply: [data: Record<string, unknown>];
    back: [];
}>();
</script>

<template>
    <div>
        <PorndbMetadataPicker
            kind="actor"
            :name="actorName"
            :current="form"
            apply-label="Apply to Form"
            @apply="emit('apply', $event)"
            @cancel="emit('back')"
        >
            <template #header="{ selected, back }">
                <div class="mb-4 flex items-center justify-between">
                    <div class="flex items-center gap-2">
                        <button
                            class="text-dim transition-colors hover:text-white"
                            @click="selected ? back() : emit('back')"
                        >
                            <Icon name="heroicons:arrow-left" size="18" />
                        </button>
                        <h3 class="text-sm font-semibold text-white">
                            {{ selected ? 'Preview Metadata' : 'Search ThePornDB' }}
                        </h3>
                    </div>
                </div>
            </template>
        </PorndbMetadataPicker>
    </div>
</template>
