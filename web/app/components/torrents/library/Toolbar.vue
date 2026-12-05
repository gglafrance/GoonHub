<script setup lang="ts">
// Library tab toolbar: the filter chips (all / linked / unlinked) and text, and the actions of
// torrents:link holders: "Find matches" (path only, or deep) and "Seed what I already have".
import type { TorrentLibrarySummary } from '~/types/torrentLink';
import type { LibraryFileFilter } from '~/utils/torrentLink';

const props = defineProps<{
    summary: TorrentLibrarySummary;
    canLink: boolean;
    canAdopt: boolean;
    busy: boolean;
}>();

const emit = defineEmits<{ find: [deep: boolean]; adopt: [] }>();

const filter = defineModel<LibraryFileFilter>('filter', { required: true });
const text = defineModel<string>('text', { required: true });
const deep = ref(false);

const chips = computed<{ id: LibraryFileFilter; label: string; count: number }[]>(() => [
    { id: 'all', label: 'All', count: props.summary.file_count },
    { id: 'linked', label: 'Linked', count: props.summary.linked },
    { id: 'unlinked', label: 'Unlinked', count: props.summary.unlinked },
]);

const btn =
    'border-border text-muted hover:border-lava/30 flex items-center gap-1 rounded-md border px-2 py-1 text-[11px] transition-colors hover:text-white disabled:opacity-40';
</script>

<template>
    <div class="flex flex-col gap-2 lg:flex-row lg:items-center lg:justify-between">
        <div class="flex flex-wrap items-center gap-1.5">
            <button
                v-for="c in chips"
                :key="c.id"
                type="button"
                class="rounded-full border px-2.5 py-0.5 text-[11px] transition-colors"
                :class="
                    filter === c.id
                        ? 'border-lava/40 bg-lava/10 text-white'
                        : 'border-border text-dim hover:text-white'
                "
                @click="filter = c.id"
            >
                {{ c.label }}
                <span class="text-dim tabular-nums">{{ c.count }}</span>
            </button>
            <input
                v-model="text"
                type="search"
                placeholder="Filter by path or scene"
                aria-label="Filter the files"
                class="border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2
                    py-1 text-xs text-white outline-none sm:w-56"
            />
        </div>
        <div v-if="canLink" class="flex flex-wrap items-center gap-1.5">
            <label
                class="text-dim flex items-center gap-1 text-[11px]"
                title="Also compare oshash and sampled pieces with library files of the same size"
            >
                <input v-model="deep" type="checkbox" class="accent-lava h-3.5 w-3.5" />
                Deep
            </label>
            <button
                type="button"
                :class="btn"
                :disabled="busy"
                title="Link the files to library scenes (by path; deep: by content too)"
                @click="emit('find', deep)"
            >
                <Icon name="heroicons:magnifying-glass" size="12" />
                Find matches
            </button>
            <button
                v-if="canAdopt"
                type="button"
                :class="btn"
                :disabled="busy"
                title="Point the missing files of this torrent at the library files and seed them"
                @click="emit('adopt')"
            >
                <Icon name="heroicons:arrow-up-tray" size="12" />
                Seed what I already have
            </button>
        </div>
    </div>
</template>
