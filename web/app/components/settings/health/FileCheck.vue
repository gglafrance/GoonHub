<script setup lang="ts">
import type { HealthCheck, LibraryHealthSummary } from '~/types/libraryHealth';

const props = defineProps<{
    summary: LibraryHealthSummary;
    task: HealthCheck | null;
    busy: boolean;
}>();

const emit = defineEmits<{
    start: [];
    cancel: [];
    refresh: [];
}>();

const lastCheck = computed(() => props.summary.last_missing_check);

const progressPct = computed(() => {
    if (!props.task || props.task.total === 0) return 0;
    return Math.min(100, (props.task.checked / props.task.total) * 100);
});

const taskLabel = computed(() =>
    props.task?.kind === 'fix_sizes' ? 'Re-reading file sizes' : 'Checking files',
);

const formatElapsed = (start: string, end?: string | null): string => {
    const ms = (end ? new Date(end) : new Date()).getTime() - new Date(start).getTime();
    const seconds = Math.max(0, Math.floor(ms / 1000));
    if (seconds < 60) return `${seconds}s`;
    const minutes = Math.floor(seconds / 60);
    if (minutes < 60) return `${minutes}m ${seconds % 60}s`;
    return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
};
</script>

<template>
    <SettingsSection
        title="File check"
        :description="`Looks for the ${summary.total_scenes.toLocaleString()} scene files on the disk. It only reads, and can be slow on network storage.`"
    >
        <template #actions>
            <button
                class="settings-button"
                title="Refresh the counts"
                aria-label="Refresh the counts"
                @click="emit('refresh')"
            >
                <Icon name="heroicons:arrow-path" size="16" />
            </button>
            <button v-if="task" class="settings-button" @click="emit('cancel')">Cancel</button>
            <button v-else :disabled="busy" class="settings-button-primary" @click="emit('start')">
                Check the files
            </button>
        </template>

        <div v-if="task" class="px-4 py-4 sm:px-5">
            <div class="mb-2 flex items-center justify-between text-[13px]">
                <div class="flex items-center gap-2">
                    <div class="h-2 w-2 animate-pulse rounded-full bg-blue-500" />
                    <span class="font-medium text-white">{{ taskLabel }}...</span>
                </div>
                <span class="text-dim text-[13px]">
                    {{ task.checked.toLocaleString() }} / {{ task.total.toLocaleString() }} &middot;
                    {{ formatElapsed(task.started_at) }}
                </span>
            </div>
            <div class="bg-void h-1.5 overflow-hidden rounded-full">
                <div
                    class="h-full rounded-full bg-blue-500 transition-all"
                    :style="{ width: `${progressPct}%` }"
                />
            </div>
            <div class="text-dim mt-2 flex gap-4 text-[13px]">
                <span>
                    Missing:
                    <span :class="task.missing > 0 ? 'text-amber-500' : 'text-white'">
                        {{ task.missing.toLocaleString() }}
                    </span>
                </span>
                <span>
                    Unreadable:
                    <span :class="task.unreadable > 0 ? 'text-lava' : 'text-white'">
                        {{ task.unreadable.toLocaleString() }}
                    </span>
                </span>
                <span v-if="task.kind === 'fix_sizes'">
                    Fixed: <span class="text-emerald">{{ task.fixed.toLocaleString() }}</span>
                </span>
            </div>
        </div>

        <div class="text-dim space-y-1 px-4 py-4 text-[13px] sm:px-5">
            <div>
                <template v-if="lastCheck">
                    Files last checked
                    <NuxtTime
                        v-if="lastCheck.completed_at"
                        :datetime="lastCheck.completed_at"
                        relative
                        class="text-white"
                    />
                    (<UiFormattedDate :datetime="lastCheck.completed_at" time />):
                    {{ lastCheck.checked.toLocaleString() }} files in
                    {{ formatElapsed(lastCheck.started_at, lastCheck.completed_at) }},
                    <span :class="lastCheck.missing > 0 ? 'text-amber-500' : ''"
                        >{{ lastCheck.missing.toLocaleString() }} missing</span
                    >,
                    <span :class="lastCheck.unreadable > 0 ? 'text-lava' : ''"
                        >{{ lastCheck.unreadable.toLocaleString() }} unreadable</span
                    >
                </template>
                <template v-else
                    >Never checked yet: missing and unreadable files are not known.</template
                >
            </div>
            <div v-if="summary.last_fix_sizes">
                Sizes last fixed
                <NuxtTime
                    v-if="summary.last_fix_sizes.completed_at"
                    :datetime="summary.last_fix_sizes.completed_at"
                    relative
                />
                ({{ summary.last_fix_sizes.status }}):
                {{ summary.last_fix_sizes.fixed.toLocaleString() }} updated,
                {{ summary.last_fix_sizes.unchanged.toLocaleString() }} still 0 bytes,
                {{ summary.last_fix_sizes.missing.toLocaleString() }} missing
            </div>
        </div>
    </SettingsSection>
</template>
