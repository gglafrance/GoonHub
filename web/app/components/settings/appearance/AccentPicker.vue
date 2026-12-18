<script setup lang="ts">
// Accent color: the instance default, the presets and (with appearance:custom_accent) any color
// from the color picker or a hex code. Shows the contrast safeguards applied to the color.
const props = withDefaults(
    defineProps<{
        /** "#rrggbb", '' for the instance default */
        modelValue: string;
        /** Accent of the instance default */
        defaultAccent: string;
        /** Theme background the accent is shown on (contrast notes) */
        background: string;
        allowCustom: boolean;
        /** Offer the "Default" choice ('') */
        showDefault?: boolean;
        disabled?: boolean;
    }>(),
    { showDefault: true, disabled: false },
);

const emit = defineEmits<{
    'update:modelValue': [value: string];
}>();

const effective = computed(() => props.modelValue || props.defaultAccent);
const isCustom = computed(() => !!props.modelValue && !isPresetAccent(props.modelValue));
const shades = computed(() => deriveAccent(effective.value, props.background));

const hexInput = ref('');
watch(
    () => props.modelValue,
    (v) => {
        if (normalizeHexColor(hexInput.value) !== normalizeHexColor(v || props.defaultAccent)) {
            hexInput.value = v || props.defaultAccent;
        }
    },
    { immediate: true },
);
const hexValid = computed(() => normalizeHexColor(hexInput.value) !== null);

function select(color: string) {
    if (props.disabled) return;
    emit('update:modelValue', color);
}

// The native color input fires on every move: the app previews it live
function onColorInput(e: Event) {
    const value = normalizeHexColor((e.target as HTMLInputElement).value);
    if (value) select(value);
}

function onHexInput() {
    const value = normalizeHexColor(hexInput.value);
    if (value) select(value);
}
</script>

<template>
    <div class="space-y-4">
        <div class="flex flex-wrap items-center gap-2">
            <button
                v-if="showDefault"
                type="button"
                class="flex h-8 items-center gap-1.5 rounded-full border px-2.5 text-[11px]
                    transition-all disabled:cursor-not-allowed disabled:opacity-50"
                :class="
                    modelValue === ''
                        ? 'border-lava/60 bg-lava/10 text-white'
                        : 'border-border text-dim hover:border-border-hover hover:text-white'
                "
                :disabled="disabled"
                :aria-pressed="modelValue === ''"
                title="Follow the instance default"
                @click="select('')"
            >
                <span
                    class="h-3.5 w-3.5 rounded-full ring-1 ring-white/15"
                    :style="{ backgroundColor: defaultAccent }"
                />
                Default
            </button>
            <button
                v-for="preset in ACCENT_PRESETS"
                :key="preset.id"
                type="button"
                class="flex h-8 w-8 items-center justify-center rounded-full border-2 transition-all
                    hover:scale-110 disabled:cursor-not-allowed disabled:opacity-50"
                :class="modelValue === preset.color ? 'border-white' : 'border-transparent'"
                :style="{ backgroundColor: preset.color }"
                :disabled="disabled"
                :title="preset.name"
                :aria-label="preset.name"
                :aria-pressed="modelValue === preset.color"
                @click="select(preset.color)"
            >
                <Icon
                    v-if="modelValue === preset.color"
                    name="heroicons:check"
                    class="h-4 w-4"
                    :style="{ color: deriveAccent(preset.color, background).on }"
                />
            </button>
        </div>

        <!-- Custom color -->
        <div v-if="allowCustom" class="flex flex-wrap items-center gap-3">
            <label
                class="relative flex h-8 w-8 cursor-pointer items-center justify-center
                    overflow-hidden rounded-full border-2"
                :class="isCustom ? 'border-white' : 'border-border'"
                :style="{ backgroundColor: isCustom ? modelValue : 'transparent' }"
                title="Pick a custom color"
            >
                <Icon v-if="!isCustom" name="heroicons:eye-dropper" class="text-dim h-4 w-4" />
                <input
                    type="color"
                    class="absolute inset-0 h-full w-full cursor-pointer opacity-0"
                    :value="effective"
                    :disabled="disabled"
                    aria-label="Custom accent color"
                    @input="onColorInput"
                />
            </label>
            <input
                v-model="hexInput"
                type="text"
                maxlength="7"
                spellcheck="false"
                class="border-border bg-surface focus:border-lava/50 h-8 w-24 rounded-lg border px-2
                    font-mono text-xs text-white outline-none"
                :class="hexValid ? '' : 'border-lava/60'"
                :disabled="disabled"
                aria-label="Accent color hex code"
                placeholder="#rrggbb"
                @input="onHexInput"
            />
            <span class="text-dim text-[11px]">Custom color</span>
        </div>
        <p v-else class="text-dim text-[11px]">
            Custom colors are not available to your account: pick one of the presets.
        </p>

        <!-- Derived shades and contrast safeguards -->
        <div class="flex flex-wrap items-center gap-3">
            <div class="flex items-center gap-1" aria-hidden="true">
                <span
                    class="h-4 w-6 rounded-l-sm"
                    :style="{ backgroundColor: shades.ember }"
                    title="Deep"
                />
                <span class="h-4 w-6" :style="{ backgroundColor: shades.base }" title="Accent" />
                <span
                    class="h-4 w-6 rounded-r-sm"
                    :style="{ backgroundColor: shades.glow }"
                    title="Hover"
                />
            </div>
            <span
                class="rounded px-2 py-0.5 text-[11px] font-semibold"
                :style="{ backgroundColor: shades.base, color: shades.on }"
            >
                Button text
            </span>
            <span v-if="shades.on !== '#ffffff'" class="text-dim text-[11px]">
                Dark text on this color for readability
            </span>
            <span v-if="shades.lightened" class="text-dim text-[11px]">
                Lightened to stay readable on this theme
            </span>
        </div>
    </div>
</template>
