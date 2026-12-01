<script setup lang="ts">
// A few common elements drawn with the theme tokens: they follow the previewed appearance.
const toggle = ref(true);
</script>

<template>
    <div class="bg-void border-border space-y-3 rounded-lg border p-4" aria-hidden="true">
        <div class="flex flex-wrap items-center gap-2">
            <span
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white transition-colors"
            >
                Primary
            </span>
            <span
                class="border-lava/30 bg-lava/10 text-lava rounded-lg border px-3 py-1.5 text-xs
                    font-medium"
            >
                Selected
            </span>
            <span class="border-border text-dim rounded-lg border px-3 py-1.5 text-xs">
                Secondary
            </span>
            <UiToggle v-model="toggle" />
        </div>
        <div class="bg-panel border-border flex gap-3 rounded-lg border p-3">
            <div class="bg-elevated h-12 w-20 shrink-0 rounded" />
            <div class="min-w-0 flex-1 space-y-1">
                <div class="truncate text-sm text-white">Scene title</div>
                <div class="text-dim text-xs">12:34 · 1080p</div>
                <div class="bg-border h-1 overflow-hidden rounded-full">
                    <div
                        class="from-ember to-lava-glow h-full w-2/3 rounded-full bg-linear-to-r
                            shadow-[0_0_8px_var(--color-lava)]"
                    />
                </div>
            </div>
        </div>
    </div>
</template>
