<script setup lang="ts">
// Exclusion rules (docs/TRACKER_INDEX.md, "Exclusions"): hide tags, categories, keywords or
// uploaders from the search, or keep them out of the index. Grouped by scope.
import type {
    TrackerAccountView,
    TrackerExclusionScope,
    TrackerExclusionView,
} from '~/types/trackerIndex';

const props = defineProps<{ accounts: TrackerAccountView[] }>();

const api = useApiTrackerIndex();
const rules = ref<TrackerExclusionView[]>([]);
const loading = ref(true);
const error = ref('');
const note = ref('');
const deleting = ref<number | null>(null);

const SCOPES: { value: TrackerExclusionScope; label: string; hint: string }[] = [
    {
        value: 'search',
        label: 'Hidden from search',
        hint: 'Kept in the index, hidden from the results unless "Show excluded" is on.',
    },
    {
        value: 'index',
        label: 'Not indexed',
        hint: 'Never stored: their content is removed from the index. Deleting the rule brings them back.',
    },
];

const groups = computed(() =>
    SCOPES.map((s) => ({ ...s, rules: rules.value.filter((r) => r.scope === s.value) })),
);
const trackerName = (id: string) =>
    id ? (props.accounts.find((a) => a.tracker === id)?.info.name ?? id) : 'All trackers';

async function load() {
    try {
        rules.value = (await api.exclusions()).exclusions ?? [];
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the exclusion rules';
    } finally {
        loading.value = false;
    }
}
onMounted(load);

async function remove(r: TrackerExclusionView) {
    deleting.value = r.id;
    note.value = '';
    error.value = '';
    try {
        const res = await api.deleteExclusion(r.id);
        if (res.revived > 0) {
            note.value = `${res.revived} torrents come back to the index (their details are read again).`;
        }
        await load();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to delete the rule';
    } finally {
        deleting.value = null;
    }
}
</script>

<template>
    <SettingsSection
        title="Exclusions"
        description="Not case sensitive. A category also matches its subcategories, a keyword is a part of the title."
    >
        <div class="space-y-5 p-4 sm:p-5">
            <SettingsTorrentsTrackersExclusionForm :accounts="accounts" @added="load" />
            <div v-if="loading" class="text-dim text-[13px]">Loading...</div>
            <div v-for="g in groups" v-show="!loading" :key="g.value" class="space-y-1.5">
                <h4 class="text-sm font-semibold text-white">
                    {{ g.label }}
                    <span class="text-dim block text-[13px] font-normal">{{ g.hint }}</span>
                </h4>
                <p v-if="g.rules.length === 0" class="text-dim text-[13px]">No rule.</p>
                <ul v-else class="flex flex-wrap gap-1.5">
                    <li
                        v-for="r in g.rules"
                        :key="r.id"
                        class="border-border bg-surface flex items-center gap-1.5 rounded-full
                            border py-1 pr-1.5 pl-3 text-[13px]"
                    >
                        <span class="text-dim">{{ r.field }}:</span>
                        <span class="text-white">{{ r.value }}</span>
                        <span class="text-dim">· {{ trackerName(r.tracker) }}</span>
                        <button
                            type="button"
                            class="text-dim hover:text-lava rounded-full p-0.5 disabled:opacity-40"
                            :disabled="deleting === r.id"
                            :aria-label="`Delete the rule ${r.field}: ${r.value}`"
                            @click="remove(r)"
                        >
                            <Icon name="heroicons:x-mark" size="14" />
                        </button>
                    </li>
                </ul>
            </div>
            <p v-if="note" class="text-emerald text-[13px]">{{ note }}</p>
            <p v-if="error" class="text-lava text-[13px]">{{ error }}</p>
        </div>
    </SettingsSection>
</template>
