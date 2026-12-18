<script setup lang="ts">
// Switches: freeleech only, hide dead torrents, show the excluded ones.
import type { TrackerSearchState } from '~/types/trackerIndex';

const props = defineProps<{ state: TrackerSearchState }>();
const emit = defineEmits<{ update: [patch: Partial<TrackerSearchState>] }>();

type FlagKey = 'freeleech' | 'hideDead' | 'showExcluded';
const flags: { key: FlagKey; label: string; hint: string }[] = [
    { key: 'freeleech', label: 'Freeleech only', hint: 'Downloads that do not count' },
    { key: 'hideDead', label: 'Hide dead', hint: 'Leave out torrents without seeders' },
    {
        key: 'showExcluded',
        label: 'Show excluded',
        hint: 'Also show what the "Hide from search" exclusion rules hide',
    },
];

const value = (key: FlagKey) => props.state[key];
</script>

<template>
    <div class="space-y-1.5">
        <div
            v-for="f in flags"
            :key="f.key"
            class="flex items-center justify-between gap-2"
            :title="f.hint"
        >
            <span class="text-xs text-white/80">{{ f.label }}</span>
            <UiToggle
                :model-value="value(f.key)"
                @update:model-value="emit('update', { [f.key]: $event })"
            />
        </div>
    </div>
</template>
