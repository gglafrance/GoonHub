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
    <div class="px-4 py-4 sm:px-5">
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
                        class="border-border text-dim rounded-full border px-2 py-0.5 text-xs"
                    >
                        Off
                    </span>
                    <span
                        v-if="webhook.queue_length > 0"
                        class="text-dim text-xs"
                        :title="`${webhook.queue_length} message(s) waiting`"
                    >
                        {{ webhook.queue_length }} queued
                    </span>
                </div>
                <p class="text-dim mt-0.5 font-mono text-xs break-all">
                    {{ webhook.url_masked }}
                </p>
            </div>
            <div class="flex shrink-0 flex-wrap items-center gap-2">
                <button
                    v-if="canManage"
                    :disabled="testing"
                    class="settings-button"
                    @click="emit('test')"
                >
                    {{ testing ? 'Sending...' : 'Send test' }}
                </button>
                <button
                    class="settings-button"
                    :class="{ 'text-white': showLog }"
                    @click="showLog = !showLog"
                >
                    Deliveries
                </button>
                <button
                    v-if="canManage"
                    class="text-dim flex h-9 w-9 items-center justify-center rounded-lg
                        transition-colors hover:bg-white/5 hover:text-white"
                    title="Edit"
                    aria-label="Edit"
                    @click="emit('edit')"
                >
                    <Icon name="heroicons:pencil-square" size="16" />
                </button>
                <button
                    v-if="canManage"
                    class="text-dim hover:text-lava flex h-9 w-9 items-center justify-center
                        rounded-lg transition-colors hover:bg-white/5"
                    title="Delete"
                    aria-label="Delete"
                    @click="emit('delete')"
                >
                    <Icon name="heroicons:trash" size="16" />
                </button>
            </div>
        </div>

        <SettingsNotice
            v-if="webhook.disabled_reason"
            tone="error"
            class="mt-2"
            :message="webhook.disabled_reason"
        />

        <div class="mt-2 flex flex-wrap gap-1">
            <span
                v-for="label in events"
                :key="label"
                class="rounded-full border border-white/10 bg-white/5 px-2 py-0.5 text-xs
                    text-white/70"
            >
                {{ label }}
            </span>
        </div>

        <div class="text-dim mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs">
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
