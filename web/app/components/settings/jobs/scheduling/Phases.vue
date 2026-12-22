<script setup lang="ts">
import type { PhaseScheduleConfig } from '~/types/jobs';

const phases = defineModel<PhaseScheduleConfig[]>({ required: true });

const props = defineProps<{
    visiblePhases: string[];
    configuredWorkers: Record<string, number>;
}>();

const { phaseLabel } = useJobFormatting();

const shown = computed(() => phases.value.filter((p) => props.visiblePhases.includes(p.phase)));
</script>

<template>
    <SettingsSection
        title="Each kind of job"
        description="Outside its hours a job waits, it does not fail; a running one always finishes. With 0 workers in quiet hours, the number of the worker pool applies all day."
    >
        <div
            v-for="p in shown"
            :key="p.phase"
            :data-setting="settingAnchor(phaseLabel(p.phase))"
            class="flex flex-wrap items-end gap-x-8 gap-y-3 px-4 py-3.5 sm:px-5"
        >
            <div class="w-full pb-1.5 lg:w-28">
                <div class="text-sm font-medium text-white">{{ phaseLabel(p.phase) }}</div>
            </div>

            <SettingsJobsField
                v-model="p.priority"
                label="Priority"
                :of="phaseLabel(p.phase)"
                :min="0"
                :max="100"
            />

            <SettingsJobsField
                v-model="p.quiet_workers"
                label="Workers in quiet hours"
                :of="phaseLabel(p.phase)"
                :min="0"
                :max="32"
                :unit="`${props.configuredWorkers[p.phase] ?? '-'} by day`"
            />

            <div>
                <label class="text-dim mb-1 flex h-5 cursor-pointer items-center gap-2 text-[13px]">
                    <UiToggle
                        v-model="p.window_enabled"
                        :aria-label="`${phaseLabel(p.phase)}: only at some hours`"
                        class="scale-90"
                    />
                    Only between
                </label>
                <div
                    class="flex items-center gap-2 transition-opacity"
                    :class="{ 'opacity-45': !p.window_enabled }"
                >
                    <input
                        v-model="p.window_start"
                        type="time"
                        :disabled="!p.window_enabled"
                        :aria-label="`${phaseLabel(p.phase)}: from`"
                        class="settings-input disabled:opacity-100"
                    />
                    <span class="text-dim text-[13px]">and</span>
                    <input
                        v-model="p.window_end"
                        type="time"
                        :disabled="!p.window_enabled"
                        :aria-label="`${phaseLabel(p.phase)}: until`"
                        class="settings-input disabled:opacity-100"
                    />
                </div>
            </div>
        </div>
    </SettingsSection>
</template>
