<script setup lang="ts">
// New exclusion rule. A "Don't index" rule first counts the indexed torrents it would remove
// (dry run) and asks to confirm.
import type {
    TrackerAccountView,
    TrackerExclusionField,
    TrackerExclusionInput,
    TrackerExclusionScope,
} from '~/types/trackerIndex';

defineProps<{ accounts: TrackerAccountView[] }>();
const emit = defineEmits<{ added: [] }>();

const api = useApiTrackerIndex();
const FIELDS: { value: TrackerExclusionField; label: string }[] = [
    { value: 'tag', label: 'Tag' },
    { value: 'category', label: 'Category' },
    { value: 'keyword', label: 'Keyword in the title' },
    { value: 'uploader', label: 'Uploader' },
];

const tracker = ref('');
const field = ref<TrackerExclusionField>('tag');
const value = ref('');
const scope = ref<TrackerExclusionScope>('search');
const busy = ref(false);
const error = ref('');
/** Indexed torrents an index rule would remove (dry run), shown before adding it. */
const preview = ref<number | null>(null);

watch([tracker, field, value, scope], () => (preview.value = null));

const input = (): TrackerExclusionInput => ({
    tracker: tracker.value,
    field: field.value,
    value: value.value.trim(),
    scope: scope.value,
});

async function submit() {
    if (!value.value.trim()) return;
    busy.value = true;
    error.value = '';
    try {
        if (scope.value === 'index' && preview.value === null) {
            preview.value = (await api.addExclusion({ ...input(), dry_run: true })).matching;
            return;
        }
        await api.addExclusion(input());
        value.value = '';
        preview.value = null;
        emit('added');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to add the rule';
    } finally {
        busy.value = false;
    }
}

const cls =
    'border-border bg-surface focus:border-lava/40 rounded-md border px-2 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <form class="space-y-2" @submit.prevent="submit">
        <div class="flex flex-wrap items-end gap-2">
            <select v-model="tracker" :class="cls" aria-label="Tracker">
                <option value="" class="bg-panel">All trackers</option>
                <option
                    v-for="a in accounts.filter((x) => x.configured)"
                    :key="a.tracker"
                    :value="a.tracker"
                    class="bg-panel"
                >
                    {{ a.info.name }}
                </option>
            </select>
            <select v-model="field" :class="cls" aria-label="Field">
                <option v-for="f in FIELDS" :key="f.value" :value="f.value" class="bg-panel">
                    {{ f.label }}
                </option>
            </select>
            <input
                v-model="value"
                maxlength="200"
                placeholder="Value"
                aria-label="Value"
                :class="[cls, 'min-w-40 flex-1']"
            />
            <select v-model="scope" :class="cls" aria-label="Scope">
                <option value="search" class="bg-panel">Hide from search</option>
                <option value="index" class="bg-panel">Don't index</option>
            </select>
            <button
                type="submit"
                class="border-lava/40 text-lava hover:bg-lava/10 rounded-md border px-3 py-1.5
                    text-xs disabled:opacity-40"
                :disabled="busy || !value.trim()"
            >
                {{ scope === 'index' && preview !== null ? 'Confirm' : 'Add' }}
            </button>
        </div>
        <p
            v-if="preview !== null"
            class="rounded-md border border-amber-500/30 bg-amber-500/5 px-2.5 py-1.5 text-[11px]
                text-amber-400"
        >
            {{ preview.toLocaleString('en-US') }} indexed torrent{{ preview === 1 ? '' : 's' }}
            will be removed from the index (kept as excluded, no file is touched). Press Confirm to
            add the rule.
        </p>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
    </form>
</template>
