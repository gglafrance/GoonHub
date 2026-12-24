<script setup lang="ts">
// Share limits of the bulk bar: ratio and seeding times, each "global" (qBittorrent's
// default), "unlimited" or a value (minutes for the times).
import type { TorrentShareLimits } from '~/types/torrents';

defineProps<{ busy: boolean }>();
const emit = defineEmits<{ apply: [limits: TorrentShareLimits]; cancel: [] }>();

type Mode = 'global' | 'unlimited' | 'value';
interface Limit {
    key: keyof TorrentShareLimits;
    label: string;
    unit: string;
    mode: Mode;
    value: number;
}

const limits = ref<Limit[]>([
    { key: 'ratio_limit', label: 'Ratio', unit: '', mode: 'global', value: 2 },
    { key: 'seeding_time_limit', label: 'Seeding time', unit: 'min', mode: 'global', value: 1440 },
    {
        key: 'inactive_seeding_time_limit',
        label: 'Inactive seeding time',
        unit: 'min',
        mode: 'global',
        value: 60,
    },
]);

function apply() {
    const out = {} as TorrentShareLimits;
    for (const l of limits.value) {
        out[l.key] = l.mode === 'global' ? -2 : l.mode === 'unlimited' ? -1 : Math.max(0, l.value);
    }
    emit('apply', out);
}

const input =
    'border-border bg-surface rounded-md border px-2 py-1 text-[11px] text-white outline-none';
</script>

<template>
    <div class="border-border mt-2 flex flex-wrap items-end gap-3 border-t pt-2">
        <label v-for="l in limits" :key="l.key" class="text-dim flex flex-col gap-1 text-[11px]">
            {{ l.label }}
            <span class="flex gap-1">
                <select v-model="l.mode" :class="input">
                    <option value="global">Global</option>
                    <option value="unlimited">Unlimited</option>
                    <option value="value">Value</option>
                </select>
                <input
                    v-if="l.mode === 'value'"
                    v-model.number="l.value"
                    type="number"
                    min="0"
                    :step="l.unit ? 1 : 0.1"
                    :class="[input, 'w-20']"
                />
                <span v-if="l.mode === 'value' && l.unit" class="self-center">{{ l.unit }}</span>
            </span>
        </label>
        <button
            type="button"
            class="bg-lava hover:bg-lava-glow rounded-md px-3 py-1 text-[11px] font-semibold
                text-white disabled:opacity-40"
            :disabled="busy"
            @click="apply"
        >
            Apply
        </button>
        <button type="button" class="text-dim text-[11px] hover:text-white" @click="emit('cancel')">
            Cancel
        </button>
    </div>
</template>
