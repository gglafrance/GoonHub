<script setup lang="ts">
// Permanent deletion of the scenes not kept when a duplicate group is resolved.
const enabled = defineModel<boolean>('enabled', { default: false });
const delayHours = defineModel<number>('delayHours', { default: 72 });

const id = useId();
const invalid = computed(
    () => enabled.value && !(Number(delayHours.value) >= 0 && Number(delayHours.value) <= 8760),
);
useSettingsFieldCheck(() => (invalid.value ? 'Wait before deleting: enter 0 to 8,760 hours' : ''));

const presets = [
    { value: 0, label: 'Immediately' },
    { value: 24, label: '1 day' },
    { value: 72, label: '3 days' },
    { value: 168, label: '1 week' },
    { value: 720, label: '30 days' },
];

const delayLabel = computed(() => {
    const h = Number(delayHours.value) || 0;
    if (h === 0) return 'at the next cleanup (every 10 minutes)';
    if (h % 24 === 0) return `${h / 24} day${h / 24 > 1 ? 's' : ''} after resolution`;
    return `${h} hour${h > 1 ? 's' : ''} after resolution`;
});
</script>

<template>
    <SettingsSection title="The other copies">
        <SettingsSwitch
            v-model="enabled"
            label="Delete the copies not kept"
            hint="They go to the trash when you pick the video to keep. With this on, their files are then deleted for good, except on read-only storage."
        />
        <template v-if="enabled">
            <SettingsRow label="Wait before deleting" :for="id" stack>
                <template #hint>
                    Deleted {{ delayLabel }}. Until then, restore the video or cancel the deletion
                    to keep it.
                </template>
                <div class="flex flex-wrap items-center gap-2">
                    <UiSegmented v-model="delayHours" :options="presets" label="Usual delays" />
                    <input
                        :id="id"
                        v-model.number="delayHours"
                        type="number"
                        min="0"
                        max="8760"
                        class="settings-input w-24 text-right tabular-nums"
                        :class="{ 'border-lava!': invalid }"
                    />
                    <span class="text-dim text-[13px]">hours</span>
                </div>
            </SettingsRow>
        </template>
    </SettingsSection>
</template>
