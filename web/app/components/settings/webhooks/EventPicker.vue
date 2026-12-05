<script setup lang="ts">
// Event picker of a webhook, grouped by category; a selected event shows its filters.
import type { WebhookInput, WebhookListResponse } from '~/types/webhooks';

const props = defineProps<{
    modelValue: WebhookInput;
    catalog: WebhookListResponse['catalog'];
}>();

const emit = defineEmits<{ 'update:modelValue': [value: WebhookInput] }>();

const groups = computed(() => groupWebhookEvents(props.catalog.events, props.catalog.categories));
const selected = computed(() => new Set(props.modelValue.events));

const toggle = (key: string) =>
    emit('update:modelValue', toggleWebhookEvent(props.modelValue, key));
</script>

<template>
    <div class="space-y-3">
        <div class="flex items-baseline justify-between">
            <span class="text-dim text-[10px] font-medium tracking-wider uppercase">Events</span>
            <span class="text-dim text-[10px]">{{ modelValue.events.length }} selected</span>
        </div>
        <section v-for="group in groups" :key="group.category.key" class="space-y-1">
            <h4 class="text-[11px] font-semibold text-white/70">{{ group.category.label }}</h4>
            <div
                v-for="ev in group.events"
                :key="ev.key"
                class="rounded-lg border transition-colors"
                :class="
                    selected.has(ev.key)
                        ? 'border-lava/30 bg-lava/5'
                        : 'border-border/50 hover:border-white/15'
                "
            >
                <label class="flex cursor-pointer items-start gap-2.5 px-3 py-2">
                    <input
                        type="checkbox"
                        class="accent-lava mt-0.5 h-3.5 w-3.5 shrink-0"
                        :checked="selected.has(ev.key)"
                        @change="toggle(ev.key)"
                    />
                    <span class="min-w-0">
                        <span class="flex flex-wrap items-center gap-1.5 text-xs text-white">
                            {{ ev.label }}
                            <span
                                v-if="ev.digest"
                                class="rounded-full border border-white/10 px-1.5 text-[9px]
                                    text-white/50"
                            >
                                digest
                            </span>
                        </span>
                        <span class="text-dim block text-[10px]">{{ ev.description }}</span>
                    </span>
                </label>
                <SettingsWebhooksFilterFields
                    v-if="selected.has(ev.key) && ev.filters?.length"
                    :event-type="ev"
                    :model-value="modelValue"
                    :audit-actions="catalog.audit_actions"
                    :audit-categories="catalog.audit_categories"
                    class="border-t border-white/5 px-3 py-2"
                    @update:model-value="(v: WebhookInput) => emit('update:modelValue', v)"
                />
            </div>
        </section>
    </div>
</template>
