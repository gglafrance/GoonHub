<script setup lang="ts">
// Config form of the marker_compilation widget.
const config = defineModel<Record<string, unknown>>({ required: true });

const clipSeconds = computed({
    get: () => (typeof config.value.clip_seconds === 'number' ? config.value.clip_seconds : 15),
    set: (v: number) =>
        (config.value = {
            ...config.value,
            clip_seconds: Math.min(120, Math.max(3, Math.round(Number(v) || 15))),
        }),
});
</script>

<template>
    <div class="space-y-3">
        <SettingsHomepageWidgetConfigMarkersMarkerFilters v-model="config" with-order />
        <div>
            <label class="mb-1.5 block text-[13px] font-medium text-white">
                Clip length without end
            </label>
            <div class="flex items-center gap-2">
                <input
                    v-model.number="clipSeconds"
                    type="number"
                    min="3"
                    max="120"
                    class="settings-input w-20"
                />
                <span class="text-dim text-xs">
                    seconds played for markers without an end time
                </span>
            </div>
        </div>
    </div>
</template>
