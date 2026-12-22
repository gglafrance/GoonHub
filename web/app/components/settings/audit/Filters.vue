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

const inputClass = 'settings-input w-full min-w-0';
const selectClass = 'settings-select w-full';
const labelClass = 'text-dim mb-1.5 block text-[13px]';
</script>

<template>
    <div class="settings-panel grid gap-3 p-4 sm:grid-cols-2 lg:grid-cols-4">
        <label v-if="showActors">
            <span :class="labelClass">User</span>
            <select
                :value="filters.actorId"
                :class="selectClass"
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
            <span :class="labelClass">Done by</span>
            <select
                :value="filters.actorKind"
                :class="selectClass"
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
                :class="selectClass"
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
                :class="selectClass"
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
                :class="selectClass"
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
                    placeholder="Type"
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
            <button type="button" class="settings-button" @click="reset">Reset filters</button>
        </div>
    </div>
</template>
