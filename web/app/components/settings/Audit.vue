<script setup lang="ts">
// Settings > Audit log (docs/AUDIT_LOG.md): who did what, newest first, with search, filters,
// pagination, a details drawer and the CSV export. audit:view sees everyone, audit:view_own
// only one's own actions (the server applies the scope).
import type { AuditEntry, AuditFacets } from '~/types/audit';
import type { AuditFilterState } from '~/utils/audit';

const { fetchAuditLog, fetchAuditFacets } = useApiAudit();
const { error, clearMessages } = useSettingsMessage();

const facets = ref<AuditFacets | null>(null);
const entries = ref<AuditEntry[]>([]);
const total = ref(0);
const page = ref(1);
const limit = ref(50);
const loading = ref(false);
const filters = ref<AuditFilterState>(emptyAuditFilters());
const filtersOpen = ref(false);
const selected = ref<AuditEntry | null>(null);

const filterCount = computed(() => activeAuditFilterCount(filters.value));
const apiParams = computed(() => auditFilterParams(filters.value));
const exportUrl = computed(() => auditExportUrl(filters.value));

let loadSeq = 0;
const load = async () => {
    const seq = ++loadSeq;
    loading.value = true;
    clearMessages();
    try {
        const res = await fetchAuditLog(apiParams.value, page.value, limit.value);
        if (seq !== loadSeq) return;
        entries.value = res.data;
        total.value = res.pagination.total_items;
        const lastPage = Math.max(1, res.pagination.total_pages);
        if (page.value > lastPage) page.value = lastPage;
    } catch (e: unknown) {
        if (seq === loadSeq) error.value = e instanceof Error ? e.message : 'Failed to load';
    } finally {
        if (seq === loadSeq) loading.value = false;
    }
};

const loadFacets = async () => {
    try {
        facets.value = await fetchAuditFacets();
    } catch {
        facets.value = null;
    }
};

const setFilters = (next: AuditFilterState) => {
    filters.value = next;
    page.value = 1;
};

const setLimit = (value: number) => {
    limit.value = value;
    page.value = 1;
};

// Show the history of one resource or one user (from the drawer)
const focusResource = (entry: AuditEntry) => {
    setFilters({
        ...emptyAuditFilters(),
        resourceType: entry.resource_type,
        resourceId: entry.resource_id,
    });
    selected.value = null;
};
const focusActor = (entry: AuditEntry) => {
    if (!entry.actor_user_id) return;
    setFilters({ ...emptyAuditFilters(), actorId: String(entry.actor_user_id) });
    selected.value = null;
};

watch(
    () => JSON.stringify([page.value, limit.value, apiParams.value]),
    () => load(),
);
onMounted(() => Promise.all([load(), loadFacets()]));
</script>

<template>
    <div class="space-y-4">
        <SettingsNotice v-if="error" tone="error" :message="error" />
        <SettingsNotice v-if="facets && !facets.enabled" tone="warning">
            Nothing is recorded: <code class="font-mono text-xs">audit.enabled</code> is false in
            the server config.
        </SettingsNotice>

        <SettingsAuditToolbar
            :query="filters.q"
            :filters-open="filtersOpen"
            :filter-count="filterCount"
            :failures-only="filters.failuresOnly"
            @update:query="(q: string) => setFilters({ ...filters, q })"
            @update:failures-only="(v: boolean) => setFilters({ ...filters, failuresOnly: v })"
            @toggle-filters="filtersOpen = !filtersOpen"
            @refresh="load"
        >
            <a
                v-if="facets?.can_export"
                :href="exportUrl"
                download
                class="settings-button"
                title="The entries that match the filters"
            >
                <Icon name="heroicons:arrow-down-tray" size="16" />
                Export CSV
            </a>
        </SettingsAuditToolbar>
        <SettingsAuditFilters
            v-if="filtersOpen"
            :filters="filters"
            :facets="facets"
            @update:filters="setFilters"
        />

        <SettingsLoading v-if="loading && entries.length === 0" />
        <p
            v-else-if="entries.length === 0"
            class="settings-panel text-dim py-10 text-center text-[13px]"
        >
            {{
                filterCount || filters.q ? 'No entry matches the filters.' : 'Nothing recorded yet.'
            }}
        </p>
        <SettingsAuditTable
            v-else
            :entries="entries"
            :class="{ 'opacity-60': loading }"
            @select="(e: AuditEntry) => (selected = e)"
        />

        <Pagination
            v-model="page"
            :total="total"
            :limit="limit"
            show-page-size-selector
            :page-size-options="[25, 50, 100, 200]"
            :max-limit="200"
            @update:limit="setLimit"
        />

        <p v-if="facets" class="text-dim text-[13px]">
            <template v-if="facets.scope === 'own'">Only your own actions and sign-ins.</template>
            <template v-if="facets.retention_days > 0">
                Entries are kept {{ facets.retention_days }} days.
            </template>
        </p>

        <SettingsAuditDrawer
            :entry="selected"
            :can-filter-actor="facets?.scope === 'all'"
            @close="selected = null"
            @focus-resource="focusResource"
            @focus-actor="focusActor"
        />
    </div>
</template>
