<script setup lang="ts">
// Selection of the Library tab: select every file of the filter, then verify or unlink the
// linked ones among the selection (torrents:link).
import type { TorrentLibraryFile, TorrentLinkLevel } from '~/types/torrentLink';

const props = defineProps<{
    filtered: TorrentLibraryFile[];
    /** Linked files among the selection */
    linkedCount: number;
    canVerify: boolean;
    busy: boolean;
}>();

const emit = defineEmits<{ verify: [level: TorrentLinkLevel]; unlink: [] }>();
const selected = defineModel<Set<number>>('selected', { required: true });

const filteredIndexes = computed(() => props.filtered.map((f) => f.index));
const allSelected = computed(
    () =>
        filteredIndexes.value.length > 0 &&
        filteredIndexes.value.every((i) => selected.value.has(i)),
);
const someSelected = computed(
    () => !allSelected.value && filteredIndexes.value.some((i) => selected.value.has(i)),
);

function toggleAll() {
    selected.value = toggleIndexes(selected.value, filteredIndexes.value, !allSelected.value);
}

const btn =
    'border-border text-muted hover:border-lava/30 flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] transition-colors hover:text-white disabled:opacity-40';
</script>

<template>
    <div class="flex flex-wrap items-center gap-2 text-[11px]">
        <label class="text-dim flex items-center gap-1.5">
            <input
                type="checkbox"
                class="accent-lava h-3.5 w-3.5"
                :checked="allSelected"
                :indeterminate="someSelected"
                :disabled="filtered.length === 0"
                @change="toggleAll"
            />
            {{ selected.size ? `${selected.size} selected` : 'Select all' }}
        </label>
        <template v-if="selected.size">
            <button
                type="button"
                :class="btn"
                :disabled="busy || !canVerify || linkedCount === 0"
                title="Check a sample of the pieces of the linked files"
                @click="emit('verify', 'sampled')"
            >
                <Icon name="heroicons:magnifying-glass-circle" size="12" />
                Verify sampled
            </button>
            <button
                type="button"
                :class="btn"
                :disabled="busy || !canVerify || linkedCount === 0"
                title="Check every piece of the linked files (reads them entirely)"
                @click="emit('verify', 'full')"
            >
                <Icon name="heroicons:shield-check" size="12" />
                Verify full
            </button>
            <button
                type="button"
                :class="btn"
                :disabled="busy || linkedCount === 0"
                title="Forget the links (no file is touched)"
                @click="emit('unlink')"
            >
                <Icon name="heroicons:link-slash" size="12" />
                Unlink {{ linkedCount }}
            </button>
            <button
                type="button"
                class="text-dim hover:text-white"
                @click="selected = new Set<number>()"
            >
                Clear
            </button>
        </template>
    </div>
</template>
