<script setup lang="ts">
// Filters of one selected event type (only those it supports): failures only, minimum count,
// minimum severity, audit actions and categories, live event types.
import type { AuditAction, AuditCategory } from '~/types/audit';
import type { WebhookEventFilter, WebhookEventType, WebhookInput } from '~/types/webhooks';

const props = defineProps<{
    eventType: WebhookEventType;
    modelValue: WebhookInput;
    auditActions: AuditAction[];
    auditCategories: AuditCategory[];
}>();

const emit = defineEmits<{ 'update:modelValue': [value: WebhookInput] }>();

const filter = computed<WebhookEventFilter>(
    () => props.modelValue.filters[props.eventType.key] ?? {},
);
const has = (f: Parameters<typeof supportsFilter>[1]) => supportsFilter(props.eventType, f);

const set = <K extends keyof WebhookEventFilter>(field: K, value: WebhookEventFilter[K]) =>
    emit(
        'update:modelValue',
        setWebhookFilter(props.modelValue, props.eventType.key, field, value),
    );

const toggleIn = (field: 'actions' | 'categories', key: string) => {
    const list = filter.value[field] ?? [];
    set(field, list.includes(key) ? list.filter((k) => k !== key) : [...list, key]);
};

const actionQuery = ref('');
const actionCategory = ref('');
const visibleActions = computed(() => {
    const q = actionQuery.value.trim().toLowerCase();
    return auditActionsOf(props.auditActions, actionCategory.value).filter(
        (a) => !q || a.key.includes(q) || a.label.toLowerCase().includes(q),
    );
});

const typesText = ref((filter.value.types ?? []).join(', '));
watch(typesText, (t) => set('types', splitList(t)));

const inputClass = `border-border bg-void/80 rounded-md border px-2 py-1 text-[11px] text-white
    focus:border-white/20 focus:outline-none`;
</script>

<template>
    <div class="space-y-2 text-[11px]">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <label v-if="has('only_failures')" class="flex items-center gap-1.5 text-white/80">
                <input
                    type="checkbox"
                    class="accent-lava h-3 w-3"
                    :checked="!!filter.only_failures"
                    @change="set('only_failures', ($event.target as HTMLInputElement).checked)"
                />
                Failures only
            </label>
            <label v-if="has('min_count')" class="flex items-center gap-1.5 text-white/80">
                {{ eventType.digest ? 'Send when at least' : 'Only when at least' }}
                <input
                    type="number"
                    min="0"
                    :class="inputClass"
                    class="w-20"
                    :value="filter.min_count ?? 0"
                    @change="
                        set(
                            'min_count',
                            Math.max(0, Number(($event.target as HTMLInputElement).value) || 0),
                        )
                    "
                />
                {{ eventType.digest ? 'in the window' : 'items' }}
            </label>
            <label v-if="has('min_severity')" class="flex items-center gap-1.5 text-white/80">
                Minimum severity
                <select
                    :class="inputClass"
                    :value="filter.min_severity ?? ''"
                    @change="
                        set(
                            'min_severity',
                            ($event.target as HTMLSelectElement)
                                .value as WebhookEventFilter['min_severity'],
                        )
                    "
                >
                    <option value="">Any</option>
                    <option value="notice">Notice</option>
                    <option value="warning">Warning</option>
                    <option value="critical">Critical</option>
                </select>
            </label>
        </div>

        <div v-if="has('categories')">
            <span class="text-dim mb-1 block text-[10px]">Categories</span>
            <div class="flex flex-wrap gap-1">
                <button
                    v-for="c in auditCategories"
                    :key="c.key"
                    type="button"
                    class="rounded-full border px-2 py-0.5 text-[10px] transition-colors"
                    :class="
                        filter.categories?.includes(c.key)
                            ? 'border-lava/40 bg-lava/10 text-lava'
                            : 'border-border text-dim hover:text-white'
                    "
                    @click="toggleIn('categories', c.key)"
                >
                    {{ c.label }}
                </button>
            </div>
        </div>

        <div v-if="has('actions')">
            <div class="mb-1 flex flex-wrap items-center gap-2">
                <span class="text-dim text-[10px]">
                    Actions ({{ filter.actions?.length ?? 0 }} picked)
                </span>
                <input
                    v-model="actionQuery"
                    :class="inputClass"
                    class="min-w-0 flex-1"
                    placeholder="Search actions"
                />
                <select v-model="actionCategory" :class="inputClass">
                    <option value="">All categories</option>
                    <option v-for="c in auditCategories" :key="c.key" :value="c.key">
                        {{ c.label }}
                    </option>
                </select>
            </div>
            <div class="border-border/50 max-h-40 overflow-y-auto rounded-md border p-1">
                <label
                    v-for="a in visibleActions"
                    :key="a.key"
                    class="flex cursor-pointer items-center gap-2 rounded px-1.5 py-0.5
                        hover:bg-white/5"
                >
                    <input
                        type="checkbox"
                        class="accent-lava h-3 w-3"
                        :checked="filter.actions?.includes(a.key)"
                        @change="toggleIn('actions', a.key)"
                    />
                    <span class="min-w-0 flex-1 truncate text-white/80">{{ a.label }}</span>
                    <code class="text-dim shrink-0 text-[9px]">{{ a.key }}</code>
                </label>
            </div>
        </div>

        <label v-if="has('types')" class="block">
            <span class="text-dim mb-1 block text-[10px]">
                Event types, comma separated ("scene:trashed", "scan:*")
            </span>
            <input v-model="typesText" :class="inputClass" class="w-full font-mono" />
        </label>
    </div>
</template>
