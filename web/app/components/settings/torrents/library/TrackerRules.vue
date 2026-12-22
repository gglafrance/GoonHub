<script setup lang="ts">
// Tracker rules of the metadata inheritance: a scene imported from a torrent of this tracker
// gets these tags and this studio. Tags are edited as comma separated text.
import type { TorrentTrackerRule } from '~/types/torrentLink';

defineProps<{ trackers: string[] }>();
const rules = defineModel<TorrentTrackerRule[]>({ required: true });

interface Row {
    host: string;
    tags: string;
    studio: string;
}

const toRows = (list: TorrentTrackerRule[]): Row[] =>
    list.map((r) => ({ host: r.host, tags: r.tags.join(', '), studio: r.studio }));
const toRules = (list: Row[]): TorrentTrackerRule[] =>
    list.map((r) => ({ host: r.host, tags: parseTags(r.tags), studio: r.studio }));

const rows = ref<Row[]>(toRows(rules.value));

// a reload or a save from the parent replaces the rows (not the echo of our own edits)
watch(
    rules,
    (v) => {
        if (JSON.stringify(v) !== JSON.stringify(toRules(rows.value))) rows.value = toRows(v);
    },
    { deep: true },
);

function emitRows() {
    rules.value = toRules(rows.value);
}

function update(i: number, p: Partial<Row>) {
    rows.value = rows.value.map((r, j) => (j === i ? { ...r, ...p } : r));
    emitRows();
}

function addRow() {
    rows.value = [...rows.value, { host: '', tags: '', studio: '' }];
    emitRows();
}

function removeRow(i: number) {
    rows.value = rows.value.filter((_, j) => j !== i);
    emitRows();
}
</script>

<template>
    <SettingsRow
        label="Tracker rules"
        hint="Scenes imported from a torrent of the tracker get these tags and this studio."
        stack
    >
        <div class="space-y-3">
            <div
                v-for="(r, i) in rows"
                :key="i"
                class="grid gap-2 sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-end"
            >
                <label class="text-dim text-[13px]">
                    Tracker host
                    <input
                        :value="r.host"
                        list="torrent-link-trackers"
                        placeholder="tracker.example.org"
                        class="settings-input mt-1 w-full"
                        @input="update(i, { host: ($event.target as HTMLInputElement).value })"
                    />
                </label>
                <label class="text-dim text-[13px]">
                    Tags, comma separated
                    <input
                        :value="r.tags"
                        class="settings-input mt-1 w-full"
                        @input="update(i, { tags: ($event.target as HTMLInputElement).value })"
                    />
                </label>
                <label class="text-dim text-[13px]">
                    Studio
                    <input
                        :value="r.studio"
                        class="settings-input mt-1 w-full"
                        @input="update(i, { studio: ($event.target as HTMLInputElement).value })"
                    />
                </label>
                <button
                    type="button"
                    class="text-dim hover:text-lava flex h-9 items-center justify-center gap-1 px-2
                        text-[13px]"
                    aria-label="Remove the rule"
                    title="Remove the rule"
                    @click="removeRow(i)"
                >
                    <Icon name="heroicons:trash" size="16" />
                    <span class="sm:hidden">Remove</span>
                </button>
            </div>
            <button type="button" class="settings-button" @click="addRow">
                <Icon name="heroicons:plus" size="15" />
                Add a rule
            </button>
        </div>
        <datalist id="torrent-link-trackers">
            <option v-for="t in trackers" :key="t" :value="t" />
        </datalist>
    </SettingsRow>
</template>
