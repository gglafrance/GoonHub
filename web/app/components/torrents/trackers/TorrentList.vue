<script setup lang="ts">
// Torrents of a tracker card (hit-and-run risk or issues): name (link to the torrent),
// seeding time or remaining time, issue badge and message. Shows 10, then all on demand.
import type { TrackerTorrentRef } from '~/types/torrentSeeding';

const props = defineProps<{
    items: TrackerTorrentRef[];
    total: number;
    mode: 'hnr' | 'issues';
    empty: string;
}>();

const expanded = ref(false);
const shown = computed(() => (expanded.value ? props.items : props.items.slice(0, 10)));
</script>

<template>
    <div>
        <p v-if="items.length === 0" class="text-dim py-2 text-[11px]">{{ empty }}</p>
        <ul v-else class="divide-border/50 divide-y">
            <li
                v-for="t in shown"
                :key="t.id + (t.kind ?? '')"
                class="flex items-center gap-2 py-1.5 text-[11px]"
            >
                <NuxtLink
                    :to="`/torrents/${t.id}?tab=seeding`"
                    class="min-w-0 flex-1 truncate text-white hover:underline"
                    :title="t.name"
                >
                    {{ t.name }}
                </NuxtLink>
                <template v-if="mode === 'hnr'">
                    <span class="text-dim shrink-0 tabular-nums" title="Seeding time">
                        {{ formatSeedDuration(t.seeding_time) }}
                    </span>
                    <span class="shrink-0 text-amber-400 tabular-nums" title="Still needed">
                        {{ formatSeedDuration(t.remaining) }} left
                    </span>
                </template>
                <template v-else>
                    <span
                        v-if="t.message"
                        class="text-dim hidden max-w-60 truncate sm:inline"
                        :title="t.message"
                    >
                        {{ t.message }}
                    </span>
                    <span
                        class="shrink-0 rounded px-1.5 py-0.5 text-[10px]"
                        :class="
                            TRACKER_ISSUES[t.kind ?? '']?.tone === 'warning'
                                ? 'bg-amber-400/10 text-amber-400'
                                : 'bg-lava/10 text-lava'
                        "
                    >
                        {{ TRACKER_ISSUES[t.kind ?? '']?.label ?? t.kind }}
                    </span>
                </template>
            </li>
        </ul>
        <button
            v-if="items.length > 10"
            type="button"
            class="text-dim mt-1 text-[10px] hover:text-white"
            @click="expanded = !expanded"
        >
            {{ expanded ? 'Show less' : `Show all ${items.length}` }}
            <span v-if="total > items.length">(first {{ items.length }} of {{ total }})</span>
        </button>
    </div>
</template>
