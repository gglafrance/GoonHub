<script setup lang="ts">
// Filters panel of the audit log: user, category, action, severity, resource and date range.
// Every change is applied right away.
import type { AuditFacets } from '~/types/audit';
import type { AuditFilterState } from '~/utils/audit';

const props = defineProps<{
    filters: AuditFilterState;
    facets: AuditFacets | null;
}>();

const emit = defineEmits<{ 'update:filters': [value: AuditFilterState] }>();

const set = <K extends keyof AuditFilterState>(key: K, value: AuditFilterState[K]) => {
    const next = { ...props.filters, [key]: value };
    // An action of another category would match nothing
    if (key === 'category' && next.action) {
        const action = props.facets?.actions.find((a) => a.key === next.action);
        if (action && value && action.category !== value) next.action = '';
    }
    emit('update:filters', next);
};

const textFrom = (event: Event) => (event.target as HTMLInputElement | HTMLSelectElement).value;

const actions = computed(() => auditActionsOf(props.facets?.actions ?? [], props.filters.category));
const showActors = computed(() => props.facets?.scope === 'all');

const reset = () => emit('update:filters', { ...emptyAuditFilters(), q: props.filters.q });

const inputClass = `border-border bg-surface w-full rounded-md border px-2 py-1.5 text-xs
    text-white focus:border-white/20 focus:outline-none`;
const labelClass = 'text-dim mb-1 block text-[10px] font-medium tracking-wide uppercase';
</script>

<template>
    <div
        class="border-border grid gap-3 rounded-lg border bg-white/2 p-3 sm:grid-cols-2
            lg:grid-cols-4"
    >
        <label v-if="showActors">
            <span :class="labelClass">User</span>
            <select
                :value="filters.actorId"
                :class="inputClass"
                @change="set('actorId', textFrom($event))"
            >
                <option value="">Anyone</option>
                <option
                    v-for="a in facets?.actors ?? []"
                    :key="a.user_id"
                    :value="String(a.user_id)"
                >
                    {{ a.username }}
                </option>
            </select>
        </label>
        <label v-if="showActors">
            <span :class="labelClass">Actor kind</span>
            <select
                :value="filters.actorKind"
                :class="inputClass"
                @change="set('actorKind', textFrom($event))"
            >
                <option value="">Any</option>
                <option value="user">Users</option>
                <option value="system">System</option>
                <option value="anonymous">Not signed in</option>
            </select>
        </label>
        <label>
            <span :class="labelClass">Category</span>
            <select
                :value="filters.category"
                :class="inputClass"
                @change="set('category', textFrom($event))"
            >
                <option value="">Any</option>
                <option v-for="c in facets?.categories ?? []" :key="c.key" :value="c.key">
                    {{ c.label }}
                </option>
            </select>
        </label>
        <label>
            <span :class="labelClass">Action</span>
            <select
                :value="filters.action"
                :class="inputClass"
                @change="set('action', textFrom($event))"
            >
                <option value="">Any</option>
                <option v-for="a in actions" :key="a.key" :value="a.key">
                    {{ a.label }}
                </option>
            </select>
        </label>
        <label>
            <span :class="labelClass">Severity</span>
            <select
                :value="filters.severity"
                :class="inputClass"
                @change="set('severity', textFrom($event) as AuditFilterState['severity'])"
            >
                <option value="">Any</option>
                <option value="critical">Critical</option>
                <option value="warning">Warning</option>
                <option value="notice">Notice</option>
                <option value="info">Info</option>
            </select>
        </label>
        <label>
            <span :class="labelClass">Resource</span>
            <div class="flex gap-1.5">
                <input
                    :value="filters.resourceType"
                    :class="inputClass"
                    placeholder="type"
                    @change="set('resourceType', textFrom($event).trim())"
                />
                <input
                    :value="filters.resourceId"
                    :class="inputClass"
                    placeholder="ID"
                    @change="set('resourceId', textFrom($event).trim())"
                />
            </div>
        </label>
        <label>
            <span :class="labelClass">From</span>
            <input
                type="date"
                :value="filters.since"
                :class="inputClass"
                @change="set('since', textFrom($event))"
            />
        </label>
        <label>
            <span :class="labelClass">To</span>
            <input
                type="date"
                :value="filters.until"
                :class="inputClass"
                @change="set('until', textFrom($event))"
            />
        </label>
        <div class="flex items-end sm:col-span-2 lg:col-span-4">
            <button class="text-dim text-[11px] transition-colors hover:text-white" @click="reset">
                Reset filters
            </button>
        </div>
    </div>
</template>
