<script setup lang="ts">
// Size (GB), added dates and minimum seeders; applied when a field is left or on Enter.
import type { TrackerSearchState } from '~/types/trackerIndex';

defineProps<{ state: TrackerSearchState }>();
const emit = defineEmits<{ update: [patch: Partial<TrackerSearchState>] }>();

const num = (e: Event): number => {
    const n = Number((e.target as HTMLInputElement).value);
    return Number.isFinite(n) && n > 0 ? n : 0;
};
const str = (e: Event): string => (e.target as HTMLInputElement).value;

const input =
    'border-border bg-surface focus:border-lava/40 w-full min-w-0 rounded-md border px-2 py-1 text-xs text-white outline-none';
</script>

<template>
    <div class="space-y-3">
        <div class="space-y-1.5">
            <h3 class="text-dim text-[10px] font-semibold tracking-wide uppercase">Size (GB)</h3>
            <div class="flex items-center gap-1.5">
                <input
                    type="number"
                    min="0"
                    step="0.1"
                    placeholder="Min"
                    aria-label="Minimum size in GB"
                    :value="state.sizeMin || ''"
                    :class="input"
                    @change="emit('update', { sizeMin: num($event) })"
                />
                <span class="text-dim text-xs">-</span>
                <input
                    type="number"
                    min="0"
                    step="0.1"
                    placeholder="Max"
                    aria-label="Maximum size in GB"
                    :value="state.sizeMax || ''"
                    :class="input"
                    @change="emit('update', { sizeMax: num($event) })"
                />
            </div>
        </div>
        <div class="space-y-1.5">
            <h3 class="text-dim text-[10px] font-semibold tracking-wide uppercase">Added</h3>
            <label class="text-dim flex items-center gap-2 text-[11px]">
                <span class="w-10">After</span>
                <input
                    type="date"
                    :value="state.addedAfter"
                    :class="input"
                    @change="emit('update', { addedAfter: str($event) })"
                />
            </label>
            <label class="text-dim flex items-center gap-2 text-[11px]">
                <span class="w-10">Before</span>
                <input
                    type="date"
                    :value="state.addedBefore"
                    :class="input"
                    @change="emit('update', { addedBefore: str($event) })"
                />
            </label>
        </div>
        <label class="block space-y-1.5">
            <span class="text-dim text-[10px] font-semibold tracking-wide uppercase">
                Seeders at least
            </span>
            <input
                type="number"
                min="0"
                step="1"
                :value="state.minSeeders || ''"
                placeholder="0"
                :class="input"
                @change="emit('update', { minSeeders: Math.floor(num($event)) })"
            />
        </label>
    </div>
</template>
