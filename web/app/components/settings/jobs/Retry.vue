<script setup lang="ts">
import type { RetryConfig } from '~/types/jobs';

const { fetchRetryConfig, updateRetryConfig } = useApi();
const { phaseLabel } = useJobFormatting();

const label = (phase: string) => (phase === 'scan' ? 'Library scan' : phaseLabel(phase));

const configs = ref<RetryConfig[] | null>(null);
// What the server has, by phase
const stored = ref<Record<string, string>>({});
const loadError = ref('');

const payload = (c: RetryConfig) => ({
    phase: c.phase,
    max_retries: c.max_retries,
    initial_delay_seconds: c.initial_delay_seconds,
    max_delay_seconds: c.max_delay_seconds,
    backoff_factor: c.backoff_factor,
});
const changed = computed(() =>
    (configs.value ?? []).filter((c) => JSON.stringify(payload(c)) !== stored.value[c.phase]),
);

onMounted(async () => {
    try {
        const list: RetryConfig[] = await fetchRetryConfig();
        stored.value = Object.fromEntries(list.map((c) => [c.phase, JSON.stringify(payload(c))]));
        configs.value = sortByPhase(list);
    } catch (e: unknown) {
        loadError.value = e instanceof Error ? e.message : 'The settings could not be loaded';
    }
});

useSettingsForm({
    dirty: () => changed.value.length > 0,
    save: async () => {
        for (const config of [...changed.value]) {
            const body = payload(config);
            await updateRetryConfig(body);
            stored.value[config.phase] = JSON.stringify(body);
        }
    },
    discard: () => {
        for (const config of changed.value) {
            Object.assign(config, JSON.parse(stored.value[config.phase]!));
        }
    },
});

const formatDelay = (seconds: number): string => {
    if (seconds < 60) return `${seconds} s`;
    if (seconds < 3600) return `${Math.floor(seconds / 60)} min`;
    return `${Math.floor(seconds / 3600)} h`;
};

const SHOWN_WAITS = 5;
/** The waits these numbers give, e.g. "Waits 30 s, 1 min, 2 min". */
function waits(c: RetryConfig): string {
    if (!c.max_retries) return 'Never tried again.';
    const list = Array.from({ length: Math.min(c.max_retries, SHOWN_WAITS) }, (_, i) =>
        formatDelay(
            Math.min(
                Math.round(c.initial_delay_seconds * Math.pow(c.backoff_factor, i)),
                c.max_delay_seconds,
            ),
        ),
    );
    return `Waits ${list.join(', ')}${c.max_retries > SHOWN_WAITS ? '…' : ''}.`;
}
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!configs" :rows="6" />
    <SettingsSection v-else>
        <SettingsRow
            v-for="config in configs"
            :key="config.phase"
            :label="label(config.phase)"
            :hint="waits(config)"
            stack
        >
            <div class="grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-4">
                <SettingsJobsField
                    v-model="config.max_retries"
                    label="Retries"
                    :of="label(config.phase)"
                    :min="0"
                    :max="10"
                />
                <SettingsJobsField
                    v-model="config.initial_delay_seconds"
                    label="First wait"
                    :of="label(config.phase)"
                    :min="1"
                    :max="86400"
                    unit="s"
                />
                <SettingsJobsField
                    v-model="config.backoff_factor"
                    label="Then multiplied by"
                    :of="label(config.phase)"
                    :min="1"
                    :max="5"
                    :step="0.1"
                />
                <SettingsJobsField
                    v-model="config.max_delay_seconds"
                    label="Longest wait"
                    :of="label(config.phase)"
                    :min="1"
                    :max="86400"
                    unit="s"
                />
            </div>
        </SettingsRow>
        <p class="text-dim px-4 py-3.5 text-[13px] sm:px-5">
            A job that still fails after its last retry goes to
            <NuxtLink
                to="/settings?tab=jobs&subtab=dlq"
                class="text-white underline underline-offset-2"
                >Dead letters</NuxtLink
            >.
        </p>
    </SettingsSection>
</template>
