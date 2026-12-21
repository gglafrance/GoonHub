<script setup lang="ts">
import type { RankedItem, RankedType } from '~/types/duels';

// The items never shown in duels ("never show again"), to bring them back.
const props = defineProps<{ type: RankedType }>();
const emit = defineEmits<{ close: [] }>();

const api = useApiDuels();
const items = ref<RankedItem[] | null>(null);
const error = ref('');

onMounted(async () => {
    try {
        items.value = await api.fetchHidden(props.type);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load';
    }
});

async function bringBack(item: RankedItem) {
    error.value = '';
    try {
        await api.unhide(props.type, item.id);
        items.value = (items.value ?? []).filter((i) => i.id !== item.id);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save';
    }
}
</script>

<template>
    <DuelsModal title="Hidden from the duels" icon="heroicons:eye-slash" @close="emit('close')">
        <UiErrorAlert v-if="error" :message="error" class="mb-3" />
        <div v-if="!items && !error" class="flex justify-center py-8"><LoadingSpinner /></div>
        <p v-else-if="items?.length === 0" class="text-dim py-8 text-center text-xs">
            Nothing is hidden.
        </p>
        <ul v-else class="divide-border divide-y">
            <li v-for="item in items ?? []" :key="item.id" class="flex items-center gap-3 py-2">
                <img
                    v-if="rankedItemImage(item)"
                    :src="rankedItemImage(item)!"
                    alt=""
                    loading="lazy"
                    class="h-9 w-14 shrink-0 rounded object-cover"
                />
                <span class="min-w-0 flex-1 truncate text-xs text-white">
                    {{ item.name || 'Untitled' }}
                </span>
                <button
                    type="button"
                    class="border-border text-dim shrink-0 rounded-md border px-2.5 py-1 text-[11px]
                        transition-colors hover:text-white"
                    @click="bringBack(item)"
                >
                    Show again
                </button>
            </li>
        </ul>
    </DuelsModal>
</template>
