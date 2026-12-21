<script setup lang="ts">
import type { PmvMixLevel, PmvRhythm, PmvSectionKind, PmvSettings } from '~/types/pmv';

// Volumes of the music and of the videos, for the whole PMV and by kind of section, and the
// effects on the beat (docs/PMV.md "Sound and effects").
const props = defineProps<{ rhythm: PmvRhythm; time: number }>();
const model = defineModel<PmvSettings>({ required: true });

const KINDS: PmvSectionKind[] = ['calm', 'build', 'drop'];
const mix = computed(() => model.value.mix);
const here = computed(
    () => props.rhythm.sections[sectionIndexAt(props.rhythm.sections, props.time)],
);

/** Rows: the whole PMV, each kind of section, and the section at the position. */
const rows = computed(() => [
    { key: '', label: 'Everywhere' },
    ...KINDS.map((k) => ({ key: k as string, label: PMV_SECTION_LABELS[k] })),
    ...(here.value ? [{ key: here.value.id, label: `This section only` }] : []),
]);
const own = (key: string) => (key ? mix.value.sections?.[key] : mix.value);
const level = (key: string): PmvMixLevel => {
    if (here.value && key === here.value.id) return sectionLevel(mix.value, here.value);
    return own(key) ?? mix.value;
};

const setSections = (sections: Record<string, PmvMixLevel>) =>
    (model.value = { ...model.value, mix: { ...mix.value, sections } });
const setLevel = (key: string, field: keyof PmvMixLevel, e: Event) => {
    const value = Number((e.target as HTMLInputElement).value);
    if (!key) model.value = { ...model.value, mix: { ...mix.value, [field]: value } };
    else {
        const { music, original } = level(key);
        setSections({ ...mix.value.sections, [key]: { music, original, [field]: value } });
    }
};
const clear = (key: string) =>
    setSections(
        Object.fromEntries(Object.entries(mix.value.sections ?? {}).filter(([k]) => k !== key)),
    );

const effects = computed(() => model.value.effects);
const setEffect = (patch: Partial<PmvSettings['effects']>) =>
    (model.value = { ...model.value, effects: { ...effects.value, ...patch } });
const EFFECTS: { key: 'flash' | 'zoom' | 'fade'; label: string; hint: string }[] = [
    { key: 'zoom', label: 'Zoom', hint: 'The picture pulses on the beat' },
    { key: 'flash', label: 'Flash', hint: 'A flash on the cuts of the drops, at most 3 a second' },
    { key: 'fade', label: 'Fade', hint: 'A short fade on the cuts of the calm parts' },
];
</script>

<template>
    <div class="space-y-5 text-xs">
        <section class="space-y-2">
            <h3 class="font-medium text-white">Sound</h3>
            <div class="text-dim grid grid-cols-[5.5rem_1fr_1fr_1rem] items-center gap-x-3 gap-y-2">
                <span />
                <span>Music</span>
                <span>Videos</span>
                <span />
                <template v-for="row in rows" :key="row.key">
                    <span :class="own(row.key) ? 'text-white' : ''">{{ row.label }}</span>
                    <input
                        v-for="field in ['music', 'original'] as const"
                        :key="field"
                        type="range"
                        min="0"
                        max="100"
                        step="5"
                        :value="level(row.key)[field]"
                        class="accent-lava w-full min-w-0"
                        :class="{ 'opacity-50': !own(row.key) }"
                        :title="`${level(row.key)[field]}%`"
                        :aria-label="`${field === 'music' ? 'Music' : 'Videos'}, ${row.label}`"
                        @input="setLevel(row.key, field, $event)"
                    />
                    <button
                        v-if="row.key && own(row.key)"
                        type="button"
                        class="hover:text-white"
                        title="Same as the row above"
                        aria-label="Remove this setting"
                        @click="clear(row.key)"
                    >
                        <Icon name="heroicons:x-mark" size="13" />
                    </button>
                    <span v-else />
                </template>
            </div>
            <p class="text-dim text-[11px]">
                On iPhone and iPad the volume of the videos cannot be changed: their sound is on or
                off.
            </p>
        </section>

        <section class="space-y-2">
            <h3 class="font-medium text-white">Effects</h3>
            <label
                v-for="e in EFFECTS"
                :key="e.key"
                class="flex items-center justify-between gap-3"
            >
                <span>
                    <span class="block text-white">{{ e.label }}</span>
                    <span class="text-dim text-[11px]">{{ e.hint }}</span>
                </span>
                <UiToggle
                    :model-value="effects[e.key]"
                    @update:model-value="setEffect({ [e.key]: $event })"
                />
            </label>
            <label class="flex items-center gap-3">
                <span class="text-dim">Strength</span>
                <input
                    type="range"
                    min="0"
                    max="100"
                    step="5"
                    :value="effects.strength"
                    class="accent-lava flex-1"
                    @input="
                        setEffect({ strength: Number(($event.target as HTMLInputElement).value) })
                    "
                />
            </label>
            <p class="text-dim text-[11px]">
                No effect is played when the device asks for reduced motion.
            </p>
        </section>
    </div>
</template>
