<script setup lang="ts">
// Trackers searched (none ticked: all of them) and the source (index, or live on every
// tracker).
import type { TrackerAccountView, TrackerSearchState } from '~/types/trackerIndex';

const props = defineProps<{
    accounts: TrackerAccountView[];
    selected: string[];
    source: '' | 'live';
}>();
const emit = defineEmits<{ update: [patch: Partial<TrackerSearchState>] }>();

const live = computed({
    get: () => props.source === 'live',
    set: (v: boolean) => emit('update', { source: v ? 'live' : '' }),
});
</script>

<template>
    <div class="space-y-1.5">
        <h3 class="text-dim text-[10px] font-semibold tracking-wide uppercase">Trackers</h3>
        <label
            v-for="a in accounts"
            :key="a.tracker"
            class="flex cursor-pointer items-center gap-2 text-xs text-white/80"
        >
            <input
                type="checkbox"
                class="accent-lava h-3.5 w-3.5"
                :checked="selected.includes(a.tracker)"
                @change="emit('update', { trackers: trackerToggleValue(selected, a.tracker) })"
            />
            <span class="min-w-0 flex-1 truncate">{{ a.info.name }}</span>
            <span
                class="text-[10px]"
                :class="a.index_enabled ? 'text-dim' : 'text-lava'"
                :title="a.index_enabled ? 'Searched in the local index' : 'Searched live'"
            >
                {{ a.index_enabled ? 'index' : 'live' }}
            </span>
        </label>
        <p v-if="accounts.length === 0" class="text-dim text-[11px]">No enabled account.</p>
        <div class="flex items-center justify-between gap-2 pt-1">
            <span class="text-xs text-white/80" title="Search every tracker live, not the index">
                Search live
            </span>
            <UiToggle v-model="live" />
        </div>
        <p v-if="live" class="text-dim text-[10px] leading-snug">
            Every tracker is searched on its site: slower, one page at a time, nothing stored.
        </p>
    </div>
</template>
