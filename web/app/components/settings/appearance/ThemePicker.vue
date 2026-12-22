<script setup lang="ts">
import type { ThemeDefinition } from '~/utils/themes';

// Theme cards: each one is drawn with its own colors and the accent being picked. '' is
// "follow the instance default".
const props = withDefaults(
    defineProps<{
        /** Theme id, '' for the instance default */
        modelValue: string;
        /** Theme of the instance default (shown on the Default card) */
        defaultTheme: string;
        /** Accent shown in the cards */
        accent: string;
        /** Offer the "Default" card ('') */
        showDefault?: boolean;
        disabled?: boolean;
    }>(),
    { showDefault: true, disabled: false },
);

const emit = defineEmits<{
    'update:modelValue': [value: string];
}>();

const options = computed(() => [
    ...(props.showDefault
        ? [{ id: '', theme: themeById(props.defaultTheme), label: 'Default', isDefault: true }]
        : []),
    ...THEMES.map((t) => ({ id: t.id, theme: t, label: t.name, isDefault: false })),
]);

function swatch(theme: ThemeDefinition) {
    const shades = deriveAccent(props.accent, theme.tokens.void);
    return { ...theme.tokens, accent: shades.base, on: shades.on };
}
</script>

<template>
    <div class="grid grid-cols-2 gap-3 sm:grid-cols-3">
        <button
            v-for="opt in options"
            :key="opt.id || 'default'"
            type="button"
            class="group bg-panel rounded-xl border p-2.5 text-left transition-all
                disabled:cursor-not-allowed disabled:opacity-50"
            :class="
                modelValue === opt.id
                    ? 'border-lava/60 bg-lava/5 ring-lava/30 ring-1'
                    : 'border-border hover:border-border-hover'
            "
            :disabled="disabled"
            :aria-pressed="modelValue === opt.id"
            @click="emit('update:modelValue', opt.id)"
        >
            <!-- Miniature drawn with the theme's own colors -->
            <div
                class="mb-2 overflow-hidden rounded-md border p-1.5"
                :style="{
                    backgroundColor: swatch(opt.theme).void,
                    borderColor: swatch(opt.theme).border,
                }"
                aria-hidden="true"
            >
                <div class="flex gap-1">
                    <div
                        class="h-9 w-1/3 rounded-sm"
                        :style="{ backgroundColor: swatch(opt.theme).surface }"
                    />
                    <div
                        class="flex flex-1 flex-col gap-1 rounded-sm border p-1"
                        :style="{
                            backgroundColor: swatch(opt.theme).panel,
                            borderColor: swatch(opt.theme).border,
                        }"
                    >
                        <div
                            class="h-1 w-3/4 rounded-full"
                            :style="{ backgroundColor: swatch(opt.theme).fg }"
                        />
                        <div
                            class="h-1 w-1/2 rounded-full"
                            :style="{ backgroundColor: swatch(opt.theme).dim }"
                        />
                        <div
                            class="mt-auto h-2 w-8 rounded-sm"
                            :style="{ backgroundColor: swatch(opt.theme).accent }"
                        />
                    </div>
                </div>
            </div>
            <div class="flex items-center gap-1.5">
                <span class="truncate text-sm font-medium text-white">{{ opt.label }}</span>
                <Icon
                    v-if="modelValue === opt.id"
                    name="heroicons:check-circle-solid"
                    class="text-lava h-3.5 w-3.5 shrink-0"
                />
            </div>
            <div class="text-dim line-clamp-2 text-xs">
                {{
                    opt.isDefault ? `Follows the server: ${opt.theme.name}` : opt.theme.description
                }}
            </div>
        </button>
    </div>
</template>
