<script setup lang="ts">
import type { PmvFit, PmvOrder, PmvOrientation, PmvSectionKind, PmvSettings } from '~/types/pmv';

// How the edit is made (docs/PMV.md "Generation"): a preset, and the details on demand.
defineProps<{ labels?: string[] }>();
const model = defineModel<PmvSettings>({ required: true });

const details = ref(false);
const preset = computed(() => pmvPresetOf(model.value));
const set = (patch: Partial<PmvSettings>) => (model.value = { ...model.value, ...patch });

const PACES = [
    { value: 0.5, label: 'Twice a beat' },
    { value: 1, label: 'Every beat' },
    { value: 2, label: 'Every 2 beats' },
    { value: 4, label: 'Every 4 beats' },
    { value: 8, label: 'Every 8 beats' },
    { value: 16, label: 'Every 16 beats' },
    { value: 32, label: 'Every 32 beats' },
];
const KINDS: { value: PmvSectionKind; label: string }[] = [
    { value: 'calm', label: 'Calm parts' },
    { value: 'build', label: 'Build-ups' },
    { value: 'drop', label: 'Drops' },
];
const ORDERS = [
    { value: 'intensity', label: 'Strongest moments on the drops' },
    { value: 'theme', label: 'By label, soft to intense' },
    { value: 'random', label: 'Random' },
];
const ORIENTATIONS = [
    { value: 'any', label: 'Horizontal and vertical videos' },
    { value: 'landscape', label: 'Horizontal videos only' },
    { value: 'portrait', label: 'Vertical videos only' },
];
const FITS = [
    { value: 'blur', label: 'Blurred background' },
    { value: 'crop', label: 'Crop to fill' },
    { value: 'contain', label: 'Black bars' },
];
const setPace = (kind: PmvSectionKind, v: string | number) =>
    set({ pace: { ...model.value.pace, [kind]: Number(v) } });
const setShot = (key: 'min_shot' | 'max_shot', e: Event) => {
    const v = Number((e.target as HTMLInputElement).value);
    if (v > 0) set({ [key]: v });
};
const field = 'block space-y-1 text-xs';
const input = `border-border bg-void/80 focus:border-lava/40 w-full rounded-lg border px-3 py-2
    text-sm text-white focus:outline-none`;
</script>

<template>
    <div class="space-y-4">
        <div class="grid gap-2 sm:grid-cols-3">
            <button
                v-for="p in PMV_PRESETS"
                :key="p.id"
                type="button"
                class="rounded-lg border p-3 text-left transition-colors"
                :class="
                    preset === p.id
                        ? 'border-lava/50 bg-lava/10'
                        : 'border-border bg-surface hover:border-border-hover'
                "
                :aria-pressed="preset === p.id"
                @click="set(p.settings)"
            >
                <span class="block text-xs font-semibold text-white">{{ p.label }}</span>
                <span class="text-dim text-[11px]">{{ p.description }}</span>
            </button>
        </div>

        <div class="grid gap-3 sm:grid-cols-2">
            <label :class="field">
                <span class="text-dim">Order</span>
                <UiSelectMenu
                    :model-value="model.order"
                    :options="ORDERS"
                    @update:model-value="set({ order: $event as PmvOrder })"
                />
            </label>
            <label :class="field">
                <span class="text-dim">Videos</span>
                <UiSelectMenu
                    :model-value="model.orientation"
                    :options="ORIENTATIONS"
                    @update:model-value="set({ orientation: $event as PmvOrientation })"
                />
            </label>
        </div>

        <PmvLabelOrder
            v-if="model.order === 'theme'"
            :model-value="model.label_order"
            :suggestions="labels ?? []"
            @update:model-value="set({ label_order: $event })"
        />

        <button
            type="button"
            class="text-dim flex items-center gap-1 text-xs hover:text-white"
            :aria-expanded="details"
            @click="details = !details"
        >
            <Icon
                :name="details ? 'heroicons:chevron-down' : 'heroicons:chevron-right'"
                size="13"
            />
            Fine settings
        </button>
        <div v-if="details" class="grid gap-3 sm:grid-cols-3">
            <label v-for="k in KINDS" :key="k.value" :class="field">
                <span class="text-dim">{{ k.label }}</span>
                <UiSelectMenu
                    :model-value="model.pace[k.value]"
                    :options="PACES"
                    @update:model-value="setPace(k.value, $event)"
                />
            </label>
            <label :class="field">
                <span class="text-dim">Shortest shot (s)</span>
                <input
                    type="number"
                    min="0.2"
                    max="60"
                    step="0.1"
                    :value="model.min_shot"
                    :class="input"
                    @change="setShot('min_shot', $event)"
                />
            </label>
            <label :class="field">
                <span class="text-dim">Longest shot (s)</span>
                <input
                    type="number"
                    min="0.5"
                    max="120"
                    step="0.5"
                    :value="model.max_shot"
                    :class="input"
                    @change="setShot('max_shot', $event)"
                />
            </label>
            <label :class="field">
                <span class="text-dim">Irregularity {{ Math.round(model.variation * 100) }}%</span>
                <input
                    type="range"
                    min="0"
                    max="1"
                    step="0.05"
                    :value="model.variation"
                    class="accent-lava w-full"
                    @input="set({ variation: Number(($event.target as HTMLInputElement).value) })"
                />
            </label>
            <label :class="field">
                <span class="text-dim">Other shapes than the screen</span>
                <UiSelectMenu
                    :model-value="model.fit"
                    :options="FITS"
                    @update:model-value="set({ fit: $event as PmvFit })"
                />
            </label>
            <label class="flex items-center justify-between gap-3 text-xs sm:col-span-2">
                <span>
                    <span class="block text-white">Prefer videos that play directly</span>
                    <span class="text-dim text-[11px]">
                        Those the server must convert can appear late
                    </span>
                </span>
                <UiToggle
                    :model-value="model.prefer_direct"
                    @update:model-value="set({ prefer_direct: $event })"
                />
            </label>
        </div>
    </div>
</template>
