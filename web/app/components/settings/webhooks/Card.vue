<script setup lang="ts">
// One webhook: status, masked URL, events, the automatic disable warning, last results,
// actions and the delivery log.
import type { Webhook } from '~/types/webhooks';

const props = defineProps<{
    webhook: Webhook;
    eventLabels: Map<string, string>;
    canManage: boolean;
    testing: boolean;
}>();

const emit = defineEmits<{ edit: []; test: []; delete: [] }>();

const showLog = ref(false);
const events = computed(() => props.webhook.events.map((e) => props.eventLabels.get(e) ?? e));
</script>

<template>
    <div class="border-border/60 bg-surface/30 rounded-lg border p-3">
        <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0">
                <div class="flex items-center gap-2">
                    <span
                        class="h-2 w-2 shrink-0 rounded-full"
                        :class="webhookHealthClass(webhook)"
                    />
                    <span class="truncate text-sm font-medium text-white">{{ webhook.name }}</span>
                    <span
                        v-if="!webhook.enabled"
                        class="border-border text-dim rounded-full border px-2 py-0.5 text-[10px]"
                    >
                        Off
                    </span>
                    <span
                        v-if="webhook.queue_length > 0"
                        class="text-dim text-[10px]"
                        :title="`${webhook.queue_length} message(s) waiting`"
                    >
                        {{ webhook.queue_length }} queued
                    </span>
                </div>
                <p class="text-dim mt-0.5 font-mono text-[10px] break-all">
                    {{ webhook.url_masked }}
                </p>
            </div>
            <div class="flex shrink-0 items-center gap-1">
                <button
                    v-if="canManage"
                    :disabled="testing"
                    class="border-border text-dim rounded-md border px-2 py-1 text-[11px]
                        transition-colors hover:text-white disabled:opacity-40"
                    @click="emit('test')"
                >
                    {{ testing ? 'Sending...' : 'Send test' }}
                </button>
                <button
                    class="border-border text-dim rounded-md border px-2 py-1 text-[11px]
                        transition-colors hover:text-white"
                    :class="{ 'text-white': showLog }"
                    @click="showLog = !showLog"
                >
                    Deliveries
                </button>
                <button
                    v-if="canManage"
                    class="border-border text-dim rounded-md border p-1 transition-colors
                        hover:text-white"
                    title="Edit"
                    aria-label="Edit"
                    @click="emit('edit')"
                >
                    <Icon name="heroicons:pencil-square" size="14" />
                </button>
                <button
                    v-if="canManage"
                    class="border-border text-dim hover:text-lava rounded-md border p-1
                        transition-colors"
                    title="Delete"
                    aria-label="Delete"
                    @click="emit('delete')"
                >
                    <Icon name="heroicons:trash" size="14" />
                </button>
            </div>
        </div>

        <div
            v-if="webhook.disabled_reason"
            class="border-lava/30 bg-lava/10 text-lava mt-2 flex items-start gap-2 rounded-md border
                px-2.5 py-2 text-[11px]"
        >
            <Icon name="heroicons:exclamation-triangle" size="14" class="mt-px shrink-0" />
            <span>{{ webhook.disabled_reason }}</span>
        </div>

        <div class="mt-2 flex flex-wrap gap-1">
            <span
                v-for="label in events"
                :key="label"
                class="rounded-full border border-white/10 bg-white/5 px-2 py-0.5 text-[10px]
                    text-white/70"
            >
                {{ label }}
            </span>
        </div>

        <div class="text-dim mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[10px]">
            <span v-if="webhook.last_success_at">
                Last sent <NuxtTime :datetime="webhook.last_success_at" relative />
            </span>
            <span v-if="webhook.last_failure_at" class="text-amber-400/80">
                Last failure <NuxtTime :datetime="webhook.last_failure_at" relative />
                <template v-if="webhook.consecutive_failures > 0">
                    ({{ webhook.consecutive_failures }} in a row)
                </template>
            </span>
            <span v-if="webhook.mention">Mentions {{ webhook.mention }}</span>
            <span>Digests every {{ webhook.digest_minutes }} min</span>
        </div>

        <SettingsWebhooksDeliveries v-if="showLog" :webhook-id="webhook.id" class="mt-3" />
    </div>
</template>
