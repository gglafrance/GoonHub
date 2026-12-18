<script setup lang="ts">
// One line per searched account: index or live, and while the first full read of the index
// runs, how far it is (the results are partial: live search is offered).
import type { TrackerSearchAccount } from '~/types/trackerIndex';

defineProps<{ accounts: TrackerSearchAccount[]; source: '' | 'live' }>();
const emit = defineEmits<{ live: [] }>();
</script>

<template>
    <div v-if="accounts.length" class="space-y-1.5">
        <div
            v-for="a in accounts"
            :key="a.tracker"
            class="flex flex-wrap items-center gap-x-2 gap-y-1 rounded-lg border px-3 py-1.5
                text-[11px]"
            :class="
                a.mode === 'index' && !a.complete
                    ? 'border-amber-500/25 bg-amber-500/5'
                    : 'border-border bg-panel/40'
            "
        >
            <Icon
                :name="a.mode === 'live' ? 'heroicons:signal' : 'heroicons:circle-stack'"
                size="13"
                :class="a.mode === 'live' ? 'text-lava' : 'text-emerald'"
            />
            <span class="font-medium text-white">{{ a.name }}</span>
            <span class="text-dim">
                {{ a.mode === 'live' ? 'searched live on the tracker' : 'local index' }}
            </span>
            <template v-if="a.mode === 'index' && !a.complete">
                <span class="text-amber-400">
                    Indexing in progress: {{ a.indexed.toLocaleString('en-US') }}
                    <template v-if="a.remote > 0">
                        of {{ a.remote.toLocaleString('en-US') }}
                    </template>
                    torrents indexed. Results are partial.
                </span>
                <button
                    v-if="source !== 'live'"
                    type="button"
                    class="border-lava/40 text-lava hover:bg-lava/10 ml-auto rounded-md border px-2
                        py-0.5"
                    @click="emit('live')"
                >
                    Switch to live search
                </button>
            </template>
        </div>
    </div>
</template>
