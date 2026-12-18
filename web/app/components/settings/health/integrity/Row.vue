<script setup lang="ts">
import type { IntegrityItem, IntegrityMode } from '~/types/integrity';

// One scene of the integrity list, with its error details row when expanded.
const props = defineProps<{
    row: IntegrityItem;
    canRun: boolean;
    selected: boolean;
    expanded: boolean;
    busy: boolean;
}>();

const emit = defineEmits<{
    toggleSelect: [];
    toggleExpand: [];
    recheck: [mode: IntegrityMode];
}>();

const { formatDuration } = useFormatter();

const state = computed(() => integrityItemState(props.row));

const detail = computed(() => {
    const row = props.row;
    if (row.summary) return row.summary;
    if (row.suspect) return row.suspect_error || 'Processing failed with a corruption error';
    return '';
});
</script>

<template>
    <tr class="border-border/50 border-b last:border-0">
        <td v-if="canRun" class="py-2">
            <input
                type="checkbox"
                class="accent-lava h-3 w-3 cursor-pointer"
                :checked="selected"
                :aria-label="`Select ${row.title}`"
                @change="emit('toggleSelect')"
            />
        </td>
        <td class="py-2 pr-3">
            <NuxtLink
                :to="`/watch/${row.scene_id}`"
                class="hover:text-lava block truncate text-white transition-colors"
                :title="row.title"
            >
                {{ row.title || `Scene ${row.scene_id}` }}
            </NuxtLink>
            <span class="text-dim text-[10px]">
                {{ row.duration ? formatDuration(row.duration) : 'no duration' }}
            </span>
        </td>
        <td class="py-2 pr-3">
            <span
                :class="[
                    `inline-flex items-center gap-1 rounded border px-1.5 py-px text-[10px]
                    font-medium`,
                    state.cls,
                ]"
                :title="state.label"
            >
                <Icon :name="state.icon" size="11" />
                {{ integrityStatusLabel(row.status) }}
            </span>
            <span v-if="row.mode" class="text-dim ml-1 text-[10px]">{{ row.mode }}</span>
            <div v-if="state.stale" class="text-[10px] text-amber-400">file changed</div>
            <div v-else-if="row.suspect && !row.status" class="text-[10px] text-amber-300">
                suspect, not checked yet
            </div>
        </td>
        <td class="text-dim py-2 pr-3 text-[11px]">
            <button
                v-if="detail"
                class="block w-full truncate text-left transition-colors hover:text-white"
                :title="detail"
                :aria-expanded="expanded"
                @click="emit('toggleExpand')"
            >
                {{ detail }}
            </button>
            <span v-else-if="row.error_count" class="block truncate">
                {{ row.error_count }} decode errors
            </span>
        </td>
        <td class="text-dim py-2 pr-3 text-[10px]">
            <template v-if="row.checked_at">
                <NuxtTime :datetime="row.checked_at" relative />
                <div v-if="row.check_duration_ms">
                    {{ formatCheckDuration(row.check_duration_ms) }}
                </div>
            </template>
            <span v-else>never</span>
        </td>
        <td v-if="canRun" class="py-2 text-right whitespace-nowrap">
            <button
                :disabled="busy"
                class="text-dim rounded px-1.5 py-0.5 text-[10px] font-medium transition-colors
                    hover:bg-white/10 hover:text-white disabled:opacity-40"
                title="Quick check"
                @click="emit('recheck', 'quick')"
            >
                Quick
            </button>
            <button
                :disabled="busy"
                class="text-dim rounded px-1.5 py-0.5 text-[10px] font-medium transition-colors
                    hover:bg-white/10 hover:text-white disabled:opacity-40"
                title="Full check (decodes the whole file)"
                @click="emit('recheck', 'full')"
            >
                Full
            </button>
        </td>
    </tr>
    <tr v-if="expanded" class="border-border/50 border-b">
        <td :colspan="canRun ? 6 : 4" class="pb-3">
            <p v-if="row.decoded_seconds" class="text-dim mb-1 text-[10px]">
                Decoded {{ formatDuration(Math.round(row.decoded_seconds)) }}
                <template v-if="row.expected_seconds">
                    of {{ formatDuration(Math.round(row.expected_seconds)) }}
                    declared
                </template>
                <template v-if="row.error_count">
                    &middot; {{ row.error_count }} decode errors
                </template>
            </p>
            <pre
                v-if="row.error_excerpt"
                class="bg-void/60 text-dim max-h-48 overflow-auto rounded-lg p-2 font-mono
                    text-[10px] whitespace-pre-wrap"
                >{{ row.error_excerpt }}</pre
            >
            <p v-else-if="row.suspect_error" class="text-dim text-[10px]">
                Processing error: {{ row.suspect_error }}
            </p>
        </td>
    </tr>
</template>
