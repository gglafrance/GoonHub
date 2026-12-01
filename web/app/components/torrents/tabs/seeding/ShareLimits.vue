<script setup lang="ts">
// Per-torrent share limits of qBittorrent (torrents:manage): ratio and seeding times, each
// "global" (-2), "unlimited" (-1) or a value. qBittorrent applies its share limit action when
// one is reached (never a deleting one: GoonHub refuses it).
import type { TorrentShareLimits } from '~/types/torrents';

const props = defineProps<{ torrentId: number; limits: TorrentShareLimits }>();
const emit = defineEmits<{ saved: [] }>();

const api = useApiTorrents();
type Mode = 'global' | 'unlimited' | 'value';
const modeOf = (v: number): Mode => (v === -2 ? 'global' : v === -1 ? 'unlimited' : 'value');

const ratioMode = ref<Mode>(modeOf(props.limits.ratio_limit));
const ratio = ref(props.limits.ratio_limit >= 0 ? props.limits.ratio_limit : 1);
const timeMode = ref<Mode>(modeOf(props.limits.seeding_time_limit));
const time = ref(props.limits.seeding_time_limit >= 0 ? props.limits.seeding_time_limit : 4320);
const inactiveMode = ref<Mode>(modeOf(props.limits.inactive_seeding_time_limit));
const inactive = ref(
    props.limits.inactive_seeding_time_limit >= 0 ? props.limits.inactive_seeding_time_limit : 1440,
);
const busy = ref(false);
const message = ref('');
const error = ref('');

const valueOf = (mode: Mode, v: number) => (mode === 'global' ? -2 : mode === 'unlimited' ? -1 : v);

async function save() {
    busy.value = true;
    message.value = error.value = '';
    try {
        await api.setShareLimits([props.torrentId], {
            ratio_limit: valueOf(ratioMode.value, Number(ratio.value)),
            seeding_time_limit: valueOf(timeMode.value, Math.round(Number(time.value))),
            inactive_seeding_time_limit: valueOf(
                inactiveMode.value,
                Math.round(Number(inactive.value)),
            ),
        });
        message.value = 'Share limits saved';
        emit('saved');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the share limits';
    } finally {
        busy.value = false;
    }
}

const fields = computed(() => [
    { label: 'Ratio limit', mode: ratioMode, value: ratio, step: 0.1, unit: '' },
    { label: 'Seeding time limit', mode: timeMode, value: time, step: 60, unit: 'min' },
    { label: 'Inactive seeding limit', mode: inactiveMode, value: inactive, step: 60, unit: 'min' },
]);
const input =
    'border-border bg-surface focus:border-lava/40 rounded-md border px-2 py-1 text-xs text-white outline-none';
</script>

<template>
    <section class="glass-panel space-y-3 p-4">
        <h3 class="text-sm font-semibold text-white">Share limits</h3>
        <div class="grid gap-3 md:grid-cols-3">
            <div v-for="f in fields" :key="f.label" class="space-y-1">
                <p class="text-dim text-[11px]">{{ f.label }}</p>
                <div class="flex gap-1.5">
                    <select v-model="f.mode.value" :class="input">
                        <option value="global">Global</option>
                        <option value="unlimited">Unlimited</option>
                        <option value="value">Value</option>
                    </select>
                    <input
                        v-if="f.mode.value === 'value'"
                        v-model.number="f.value.value"
                        type="number"
                        min="0"
                        :step="f.step"
                        :class="[input, 'w-24']"
                    />
                    <span
                        v-if="f.mode.value === 'value' && f.unit"
                        class="text-dim self-center text-[10px]"
                    >
                        {{ f.unit }}
                    </span>
                </div>
            </div>
        </div>
        <div class="flex items-center justify-end gap-3">
            <span v-if="message" class="text-emerald text-[11px]">{{ message }}</span>
            <span v-if="error" class="text-lava text-[11px]">{{ error }}</span>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1 text-xs font-semibold
                    text-white disabled:opacity-40"
                :disabled="busy"
                @click="save"
            >
                Apply
            </button>
        </div>
    </section>
</template>
