<script setup lang="ts">
import type { TvChannelOptions, TvEditorDefaults, TvShortMode } from '~/types/tv';

// Settings a TV channel can have of its own; an empty field follows the instance.
const options = defineModel<TvChannelOptions>({ required: true });
const props = defineProps<{ defaults: TvEditorDefaults }>();

const set = (patch: TvChannelOptions) => {
    options.value = { ...options.value, ...patch };
};
const onNumber = (key: 'repeat_hours' | 'gap_seconds', e: Event) =>
    set({ [key]: optionalNumber((e.target as HTMLInputElement).value) });

const shortOptions = computed(() => {
    const inherited = TV_SHORT_MODES.find((m) => m.value === props.defaults.short_mode);
    return [
        { value: '', label: `As the TV (${inherited?.label.toLowerCase() ?? ''})` },
        ...TV_SHORT_MODES,
    ];
});

const input =
    'border-border bg-surface focus:border-lava/40 w-20 rounded-md border px-2 py-1 text-xs text-white outline-none';
const label = 'text-dim flex flex-col gap-1 text-[11px]';
</script>

<template>
    <div class="flex flex-wrap items-end gap-4">
        <TvManageDurationInput
            :model-value="options.min_duration"
            label="Videos of at least"
            :inherit="defaults.min_duration"
            @update:model-value="set({ min_duration: $event })"
        />
        <TvManageDurationInput
            :model-value="options.max_duration"
            label="At most"
            :inherit="defaults.max_duration"
            @update:model-value="set({ max_duration: $event })"
        />
        <label :class="label">
            Short videos (up to {{ formatLength(defaults.short_max_seconds) }})
            <UiSelectMenu
                :model-value="options.short_mode ?? ''"
                :options="shortOptions"
                @update:model-value="set({ short_mode: ($event || undefined) as TvShortMode })"
            />
        </label>
        <label :class="label">
            No repeat within
            <span class="flex items-center gap-1">
                <input
                    type="number"
                    min="1"
                    max="720"
                    :class="input"
                    :value="options.repeat_hours ?? ''"
                    :placeholder="String(defaults.repeat_hours)"
                    @change="onNumber('repeat_hours', $event)"
                />
                h
            </span>
        </label>
        <label :class="label">
            Pause between programmes
            <span class="flex items-center gap-1">
                <input
                    type="number"
                    min="0"
                    max="60"
                    :class="input"
                    :value="options.gap_seconds ?? ''"
                    :placeholder="String(defaults.gap_seconds)"
                    @change="onNumber('gap_seconds', $event)"
                />
                s
            </span>
        </label>
    </div>
</template>
