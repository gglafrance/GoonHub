<script setup lang="ts">
// Delivery log of a webhook: the last messages with their result.
import type { WebhookDelivery } from '~/types/webhooks';

const props = defineProps<{ webhookId: number }>();

const { fetchDeliveries } = useApiWebhooks();
const deliveries = ref<WebhookDelivery[]>([]);
const loading = ref(true);
const error = ref('');

const load = async () => {
    loading.value = true;
    try {
        deliveries.value = (await fetchDeliveries(props.webhookId)).deliveries;
        error.value = '';
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load the deliveries';
    } finally {
        loading.value = false;
    }
};

onMounted(load);
</script>

<template>
    <div class="border-border/50 rounded-md border bg-black/20">
        <div class="flex items-center justify-between border-b border-white/5 px-2.5 py-1.5">
            <span class="text-dim text-[10px] font-semibold tracking-wider uppercase">
                Last deliveries
            </span>
            <button
                class="text-dim transition-colors hover:text-white"
                aria-label="Refresh"
                @click="load"
            >
                <Icon name="heroicons:arrow-path" size="12" />
            </button>
        </div>
        <p v-if="error" class="text-lava px-2.5 py-2 text-[11px]">{{ error }}</p>
        <p v-else-if="loading" class="text-dim px-2.5 py-2 text-[11px]">Loading...</p>
        <p v-else-if="!deliveries.length" class="text-dim px-2.5 py-2 text-[11px]">
            Nothing sent yet
        </p>
        <ul v-else class="max-h-64 divide-y divide-white/5 overflow-y-auto">
            <li
                v-for="d in deliveries"
                :key="d.id"
                class="flex flex-col gap-0.5 px-2.5 py-1.5 text-[11px] sm:flex-row sm:items-center
                    sm:gap-3"
            >
                <span class="flex items-center gap-1.5 sm:w-36 sm:shrink-0">
                    <span
                        class="h-1.5 w-1.5 shrink-0 rounded-full"
                        :class="d.status === 'success' ? 'bg-emerald' : 'bg-lava'"
                    />
                    <UiFormattedDate :datetime="d.created_at" time class="text-dim font-mono" />
                </span>
                <span class="min-w-0 flex-1 truncate text-white/80">
                    <span v-if="d.test" class="text-dim">[test] </span>{{ d.title || d.event_type }}
                </span>
                <span
                    class="shrink-0"
                    :class="d.status === 'success' ? 'text-dim' : 'text-lava'"
                    :title="d.error || undefined"
                >
                    {{ d.http_status ?? '-' }}
                    <template v-if="d.attempts > 1"> · {{ d.attempts }} tries</template>
                    · {{ d.duration_ms }} ms
                </span>
                <span v-if="d.error" class="text-lava/80 truncate sm:hidden">{{ d.error }}</span>
            </li>
        </ul>
    </div>
</template>
