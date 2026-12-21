<script setup lang="ts">
import type { TvEntry, TvPreview, TvSlot } from '~/types/tv';

// The schedule a TV channel would have with what is on screen: how many videos fit, and the
// first programmes. Nothing changes until the channel is saved.
const props = defineProps<{
    preview: TvPreview | null;
    /** The rules changed since */
    stale: boolean;
    loading: boolean;
    slots: TvSlot[];
}>();
const emit = defineEmits<{ run: [] }>();

const SHOWN = 40;

const facts = computed(() => {
    const p = props.preview;
    if (!p) return '';
    const n = (count: number, one: string) => `${count.toLocaleString('en-US')} ${one}`;
    const parts = [
        `${n(p.programmes, 'programmes')} made of ${n(p.scenes, 'videos')}`,
        p.repeats ? n(p.repeats, 'repeats sooner than asked') : 'no early repeat',
    ];
    if (p.off_air_seconds) parts.push(`${formatLength(p.off_air_seconds)} off air`);
    return parts.join(', ');
});
const ruleName = (slot: number) =>
    slot < 0 ? 'Channel' : props.slots[slot]?.name || `Slot ${slot + 1}`;
const day = (entry: TvEntry) =>
    new Date(entry.starts_at).toLocaleDateString([], { weekday: 'short' });
</script>

<template>
    <section class="glass-panel space-y-3 p-4">
        <div class="flex items-start gap-3">
            <div class="min-w-0 flex-1">
                <h4 class="text-xs font-semibold text-white">Schedule</h4>
                <p class="text-dim text-[11px]">
                    See what the channel would air before saving. Try again for another draw; what
                    is on air now stays until its end.
                </p>
            </div>
            <button
                type="button"
                class="border-border hover:border-border-hover shrink-0 rounded-lg border px-2.5
                    py-1 text-xs font-medium text-white disabled:opacity-40"
                :disabled="loading"
                @click="emit('run')"
            >
                {{ loading ? 'Making it...' : preview ? 'Try again' : 'Preview' }}
            </button>
        </div>

        <template v-if="preview">
            <p v-if="stale" class="text-muted text-[11px]">
                The rules changed since this preview: saving makes another schedule.
            </p>
            <p class="text-xs text-white/80">{{ facts }}</p>
            <ul class="text-dim flex flex-wrap gap-x-4 gap-y-1 text-[11px]">
                <li v-for="r in preview.rules" :key="r.slot">
                    {{ ruleName(r.slot) }}: {{ r.usable.toLocaleString('en-US') }} of
                    {{ r.matching.toLocaleString('en-US') }} matching videos fit
                </li>
            </ul>
            <ol
                class="border-border max-h-80 divide-y divide-white/5 overflow-y-auto rounded-lg
                    border"
                :class="{ 'opacity-50': stale }"
            >
                <li
                    v-for="e in preview.entries.slice(0, SHOWN)"
                    :key="e.starts_at"
                    class="flex gap-3 px-3 py-1.5 text-xs"
                >
                    <span class="text-dim w-20 shrink-0 tabular-nums">
                        {{ day(e) }} {{ formatAirTime(e.starts_at) }}
                    </span>
                    <span class="min-w-0 flex-1 truncate text-white/90">{{ entryTitle(e) }}</span>
                    <span class="text-dim shrink-0">
                        {{ formatLength((Date.parse(e.ends_at) - Date.parse(e.starts_at)) / 1000) }}
                    </span>
                </li>
                <li v-if="preview.entries.length === 0" class="text-dim px-3 py-3 text-xs">
                    No video matches: the channel would be off air.
                </li>
            </ol>
        </template>
    </section>
</template>
