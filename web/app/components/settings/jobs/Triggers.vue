<script setup lang="ts">
import type { TriggerConfig } from '~/types/jobs';

const { fetchTriggerConfig, updateTriggerConfig } = useApi();
const { phaseLabel } = useJobFormatting();

type TriggerType = TriggerConfig['trigger_type'];

const TYPES: Record<TriggerType, string> = {
    on_import: 'When a video is added',
    after_job: 'After another step',
    scheduled: 'On a schedule',
    manual: 'Only by hand',
};
const PHASES = [
    'metadata',
    'thumbnail',
    'sprites',
    'animated_thumbnails',
    'fingerprint',
    'integrity',
];
const PRESETS = [
    { label: 'Every 5 minutes', value: '*/5 * * * *' },
    { label: 'Every 15 minutes', value: '*/15 * * * *' },
    { label: 'Every 30 minutes', value: '*/30 * * * *' },
    { label: 'Every hour', value: '0 * * * *' },
    { label: 'Every 6 hours', value: '0 */6 * * *' },
    { label: 'Every day at midnight', value: '0 0 * * *' },
];
const CUSTOM = 'custom';

const label = (phase: string) => (phase === 'scan' ? 'Library scan' : phaseLabel(phase));

// The scan depends on no step, and only the metadata can start from the import
function typesOf(phase: string): TriggerType[] {
    if (phase === 'scan') return ['scheduled', 'manual'];
    if (phase === 'metadata') return ['on_import', 'after_job', 'scheduled', 'manual'];
    return ['after_job', 'scheduled', 'manual'];
}

const configs = ref<TriggerConfig[] | null>(null);
// What the server has, by phase
const stored = ref<Record<string, string>>({});
// Phases whose cron expression is typed
const custom = ref(new Set<string>());
const loadError = ref('');

const payload = (c: TriggerConfig) => ({
    phase: c.phase,
    trigger_type: c.trigger_type,
    after_phase: c.trigger_type === 'after_job' ? c.after_phase : null,
    cron_expression: c.trigger_type === 'scheduled' ? c.cron_expression : null,
});
const changed = computed(() =>
    (configs.value ?? []).filter((c) => JSON.stringify(payload(c)) !== stored.value[c.phase]),
);

const isPreset = (cron: string | null) => PRESETS.some((p) => p.value === cron);
function adoptCustom() {
    custom.value = new Set(
        (configs.value ?? [])
            .filter((c) => c.cron_expression && !isPreset(c.cron_expression))
            .map((c) => c.phase),
    );
}

onMounted(async () => {
    try {
        const list: TriggerConfig[] = await fetchTriggerConfig();
        stored.value = Object.fromEntries(list.map((c) => [c.phase, JSON.stringify(payload(c))]));
        configs.value = sortByPhase(list);
        adoptCustom();
    } catch (e: unknown) {
        loadError.value = e instanceof Error ? e.message : 'The settings could not be loaded';
    }
});

useSettingsForm({
    dirty: () => changed.value.length > 0,
    save: async () => {
        // Those that wait for another step go last, so that reordering steps does not look like
        // a loop halfway through
        const rank = (c: TriggerConfig) => (c.trigger_type === 'after_job' ? 1 : 0);
        for (const config of [...changed.value].sort((a, b) => rank(a) - rank(b))) {
            const body = payload(config);
            await updateTriggerConfig(body);
            stored.value[config.phase] = JSON.stringify(body);
        }
    },
    discard: () => {
        for (const config of changed.value) {
            Object.assign(config, JSON.parse(stored.value[config.phase]!));
        }
        adoptCustom();
    },
    invalid: () => {
        for (const c of changed.value) {
            if (c.trigger_type === 'after_job' && !c.after_phase)
                return `${label(c.phase)}: pick a step`;
            if (c.trigger_type === 'scheduled' && !c.cron_expression?.trim())
                return `${label(c.phase)}: enter a schedule`;
        }
        return '';
    },
});

function setType(config: TriggerConfig, type: TriggerType) {
    config.trigger_type = type;
    if (type === 'after_job') config.after_phase ??= PHASES.find((p) => p !== config.phase) ?? null;
    if (type === 'scheduled') config.cron_expression ||= '0 0 * * *';
}
function setSchedule(config: TriggerConfig, value: string) {
    if (value === CUSTOM) custom.value.add(config.phase);
    else {
        custom.value.delete(config.phase);
        config.cron_expression = value;
    }
}
const valueOf = (e: Event) => (e.target as HTMLSelectElement).value;
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!configs" :rows="6" />
    <SettingsSection v-else>
        <SettingsRow
            v-for="config in configs"
            :key="config.phase"
            :label="label(config.phase)"
            :hint="JOB_PHASE_HINTS[config.phase]"
        >
            <div class="flex w-64 max-w-full flex-col gap-2">
                <select
                    :value="config.trigger_type"
                    :aria-label="`${label(config.phase)}: when it runs`"
                    class="settings-select w-full"
                    @change="setType(config, valueOf($event) as TriggerType)"
                >
                    <option v-for="type in typesOf(config.phase)" :key="type" :value="type">
                        {{ TYPES[type] }}
                    </option>
                </select>
                <select
                    v-if="config.trigger_type === 'after_job'"
                    v-model="config.after_phase"
                    :aria-label="`${label(config.phase)}: after which step`"
                    class="settings-select w-full"
                >
                    <option
                        v-for="phase in PHASES.filter((p) => p !== config.phase)"
                        :key="phase"
                        :value="phase"
                    >
                        {{ label(phase) }}
                    </option>
                </select>
                <template v-if="config.trigger_type === 'scheduled'">
                    <select
                        :value="custom.has(config.phase) ? CUSTOM : config.cron_expression"
                        :aria-label="`${label(config.phase)}: how often`"
                        class="settings-select w-full"
                        @change="setSchedule(config, valueOf($event))"
                    >
                        <option v-for="p in PRESETS" :key="p.value" :value="p.value">
                            {{ p.label }}
                        </option>
                        <option :value="CUSTOM">Other (cron)</option>
                    </select>
                    <template v-if="custom.has(config.phase)">
                        <input
                            v-model="config.cron_expression"
                            type="text"
                            placeholder="*/5 * * * *"
                            :aria-label="`${label(config.phase)}: cron expression`"
                            class="settings-input w-full font-mono"
                        />
                        <span class="text-dim text-xs">Minute, hour, day, month, weekday</span>
                    </template>
                </template>
            </div>
        </SettingsRow>
    </SettingsSection>
</template>
