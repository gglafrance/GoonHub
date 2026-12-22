<script setup lang="ts">
import type { JobScheduleStatus, PhaseScheduleState } from '~/types/jobs';

const props = defineProps<{
    status: JobScheduleStatus;
}>();

const { phaseLabel, phaseIcon } = useJobFormatting();
const { formatDateTime } = useDateFormatter();

// Wall clock in the schedule timezone, e.g. "01:00", or "Sat 01:00" when not today.
const dayKey = (d: Date) =>
    new Intl.DateTimeFormat('en-CA', { timeZone: props.status.timezone }).format(d);

const clock = (iso: string): string => {
    const d = new Date(iso);
    const time = new Intl.DateTimeFormat('en-GB', {
        hour: '2-digit',
        minute: '2-digit',
        hourCycle: 'h23',
        timeZone: props.status.timezone,
    }).format(d);
    if (dayKey(d) === dayKey(new Date(props.status.now))) return time;
    const weekday = new Intl.DateTimeFormat('en-GB', {
        weekday: 'short',
        timeZone: props.status.timezone,
    }).format(d);
    return `${weekday} ${time}`;
};

const stateLabel = (p: PhaseScheduleState): string => {
    if (p.state === 'paused')
        return p.next_change ? `Paused until ${clock(p.next_change)}` : 'Paused';
    if (p.next_change) return `Runs until ${clock(p.next_change)}`;
    return 'Runs';
};

const workersLabel = (p: PhaseScheduleState): string => {
    const n = `${p.workers} worker${p.workers === 1 ? '' : 's'}`;
    if (p.quiet_workers === 0) return n;
    return `${n} (${p.worker_mode === 'quiet' ? 'quiet hours' : 'day'})`;
};

const quietLabel = computed(() => {
    const next = clock(props.status.quiet_hours_next_change);
    return props.status.quiet_hours ? `Quiet hours until ${next}` : `Quiet hours from ${next}`;
});

const capLabel = computed(() => {
    const s = props.status;
    if (s.max_concurrent_jobs === 0) return `${s.running_jobs} running, no global limit`;
    return `${s.running_jobs} / ${s.max_concurrent_jobs} running`;
});
</script>

<template>
    <SettingsSection
        title="Right now"
        :description="`${clock(status.now)} in ${status.timezone}. ${quietLabel}. ${capLabel}.`"
    >
        <template v-if="status.new_scene_since" #actions>
            <span
                class="text-dim text-[13px]"
                :title="`Videos added since ${formatDateTime(status.new_scene_since)} go first`"
            >
                New videos first
            </span>
        </template>
        <div
            v-for="p in status.phases"
            :key="p.phase"
            class="flex flex-wrap items-center gap-x-6 gap-y-1 px-4 py-2.5 text-[13px] sm:px-5"
        >
            <span class="flex w-32 items-center gap-2 text-sm font-medium text-white">
                <Icon :name="phaseIcon(p.phase)" size="16" class="text-dim" />
                {{ phaseLabel(p.phase) }}
            </span>
            <span
                class="flex min-w-44 flex-1 items-center gap-2"
                :class="p.state === 'paused' ? 'text-amber-300' : 'text-emerald'"
            >
                <span
                    class="h-1.5 w-1.5 rounded-full"
                    :class="p.state === 'paused' ? 'bg-amber-400' : 'bg-emerald'"
                />
                {{ stateLabel(p) }}
            </span>
            <span class="text-white/85 sm:w-40">{{ workersLabel(p) }}</span>
            <span class="text-dim tabular-nums sm:w-56 sm:text-right">
                {{ p.pending.toLocaleString() }} pending, {{ p.queued }} queued,
                {{ p.running }} running
            </span>
        </div>
    </SettingsSection>
</template>
