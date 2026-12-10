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

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2 py-1 text-xs text-white outline-none';
</script>

<template>
    <div>
        <p class="text-xs text-white">Tracker rules</p>
        <p class="text-dim mb-2 text-[11px]">
            Scenes imported from a torrent of the tracker get these tags and this studio.
        </p>
        <div class="space-y-2">
            <div
                v-for="(r, i) in rows"
                :key="i"
                class="border-border grid gap-2 rounded-lg border p-2
                    sm:grid-cols-[1fr_1fr_1fr_auto] sm:items-end sm:border-0 sm:p-0"
            >
                <label class="text-dim text-[10px]">
                    Tracker host
                    <input
                        :value="r.host"
                        list="torrent-link-trackers"
                        placeholder="tracker.example.org"
                        :class="input"
                        @input="update(i, { host: ($event.target as HTMLInputElement).value })"
                    />
                </label>
                <label class="text-dim text-[10px]">
                    Tags (comma separated)
                    <input
                        :value="r.tags"
                        :class="input"
                        @input="update(i, { tags: ($event.target as HTMLInputElement).value })"
                    />
                </label>
                <label class="text-dim text-[10px]">
                    Studio
                    <input
                        :value="r.studio"
                        :class="input"
                        @input="update(i, { studio: ($event.target as HTMLInputElement).value })"
                    />
                </label>
                <button
                    type="button"
                    class="text-dim hover:text-lava flex h-7 items-center justify-center gap-1
                        text-[11px]"
                    aria-label="Remove the rule"
                    @click="removeRow(i)"
                >
                    <Icon name="heroicons:trash" size="13" />
                    <span class="sm:hidden">Remove</span>
                </button>
            </div>
        </div>
        <datalist id="torrent-link-trackers">
            <option v-for="t in trackers" :key="t" :value="t" />
        </datalist>
        <button
            type="button"
            class="text-lava mt-2 flex items-center gap-1 text-[11px] hover:underline"
            @click="addRow"
        >
            <Icon name="heroicons:plus" size="12" />
            Add a rule
        </button>
    </div>
</template>
