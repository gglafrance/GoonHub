<script setup lang="ts">
import type { HealthAction, HealthCategory, LibraryHealthSummary } from '~/types/libraryHealth';
import type { HealthCategoryInfo } from '~/utils/libraryHealth';

const props = defineProps<{
    summary: LibraryHealthSummary;
    selected: HealthCategory | null;
    taskRunning: boolean;
    busy: boolean;
}>();

const emit = defineEmits<{
    view: [category: HealthCategory];
    action: [action: HealthAction];
}>();

const countOf = (category: HealthCategoryInfo): number | undefined =>
    props.summary.counts[category.key];

const percentOf = (count: number): string => {
    if (!props.summary.total_scenes || count === 0) return '';
    const pct = (count / props.summary.total_scenes) * 100;
    return pct < 0.1 ? '<0.1%' : `${pct.toFixed(1)}%`;
};

// Why an action cannot run right now (empty = it can)
const actionBlocker = (category: HealthCategoryInfo): string => {
    if (category.action === 'fingerprint' && !props.summary.fingerprint_enabled) {
        return 'Duplicate detection is disabled';
    }
    if (category.action === 'fix_sizes' && props.taskRunning) {
        return 'A file task is already running';
    }
    return '';
};

const note = (category: HealthCategoryInfo): string => {
    if (category.key === 'no_preview' && !props.summary.scene_preview_enabled) {
        return 'Scene previews are off in Processing > Quality';
    }
    if (category.fromCheck && countOf(category) === undefined) {
        return 'Run a file check to count them';
    }
    return '';
};
</script>

<template>
    <div class="space-y-9">
        <div v-for="(group, i) in HEALTH_GROUPS" :key="group.id" class="space-y-3">
            <SettingsSection
                :title="group.label"
                :description="
                    i === 0 ? 'You see how many jobs an action queues before it starts.' : undefined
                "
            >
                <div
                    v-for="category in group.categories"
                    :key="category.key"
                    class="flex flex-wrap items-center gap-x-5 gap-y-2.5 px-4 py-3 sm:px-5"
                    :class="{ 'bg-lava/5': selected === category.key }"
                >
                    <div class="min-w-0 flex-1 basis-56">
                        <p class="text-sm font-medium text-white">{{ category.label }}</p>
                        <p class="text-dim mt-0.5 text-[13px]">{{ category.description }}</p>
                        <p v-if="note(category)" class="mt-0.5 text-[13px] text-amber-300">
                            {{ note(category) }}
                        </p>
                    </div>
                    <div class="text-sm tabular-nums sm:w-24 sm:text-right">
                        <template v-if="countOf(category) !== undefined">
                            <span
                                class="font-semibold"
                                :class="countOf(category) === 0 ? 'text-emerald' : 'text-amber-400'"
                            >
                                {{ countOf(category)!.toLocaleString() }}
                            </span>
                            <span
                                v-if="percentOf(countOf(category)!)"
                                class="text-dim text-xs max-sm:ml-1.5 sm:block"
                            >
                                {{ percentOf(countOf(category)!) }}
                            </span>
                        </template>
                        <span v-else class="text-dim">Not known</span>
                    </div>
                    <div
                        class="flex justify-end gap-2 max-sm:ml-auto sm:w-52"
                        :class="{ 'max-sm:hidden': !countOf(category) }"
                    >
                        <button
                            v-if="category.action && (countOf(category) ?? 0) > 0"
                            :disabled="busy || actionBlocker(category) !== ''"
                            :title="actionBlocker(category) || undefined"
                            class="settings-button"
                            @click="emit('action', category.action)"
                        >
                            {{ healthActionLabel(category.action) }}
                        </button>
                        <button
                            v-if="countOf(category)"
                            class="settings-button"
                            @click="emit('view', category.key)"
                        >
                            {{ selected === category.key ? 'Hide' : 'View' }}
                        </button>
                    </div>
                </div>
            </SettingsSection>
            <!-- The scenes of the selected category, right under its group -->
            <slot v-if="group.categories.some((c) => c.key === selected)" />
        </div>
    </div>
</template>
