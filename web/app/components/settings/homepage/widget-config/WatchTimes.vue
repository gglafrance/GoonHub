<script setup lang="ts">
// Config form of the watch_times widget: period, series shown first and timezone.
const config = defineModel<Record<string, unknown>>({ required: true });

const PERIODS = [
    { value: 0, label: 'All history' },
    { value: 365, label: 'Last year' },
    { value: 90, label: 'Last 90 days' },
    { value: 30, label: 'Last 30 days' },
];

const days = computed({
    get: () => Number(config.value.days ?? 0),
    set: (v: number) => (config.value = { ...config.value, days: v }),
});

const METRICS = [
    { value: 'views', label: 'Views' },
    { value: 'jizz', label: 'O' },
];

const metric = computed({
    get: () => String(config.value.metric ?? 'views'),
    set: (v: string) => (config.value = { ...config.value, metric: v }),
});

const tz = computed({
    get: () => String(config.value.tz ?? ''),
    set: (v: string) => (config.value = { ...config.value, tz: v }),
});
</script>

<template>
    <div class="space-y-4">
        <div>
            <label class="mb-1.5 block text-[13px] font-medium text-white"> Period </label>
            <div class="flex flex-wrap gap-1.5">
                <button
                    v-for="option in PERIODS"
                    :key="option.value"
                    class="h-8 rounded-lg border px-3 text-[13px] font-medium transition-all"
                    :class="
                        days === option.value
                            ? 'border-lava/40 bg-lava/10 text-lava'
                            : 'border-border text-dim hover:text-white'
                    "
                    @click="days = option.value"
                >
                    {{ option.label }}
                </button>
            </div>
        </div>
        <div>
            <label class="mb-1.5 block text-[13px] font-medium text-white"> Shown first </label>
            <div class="flex flex-wrap gap-1.5">
                <button
                    v-for="option in METRICS"
                    :key="option.value"
                    class="h-8 rounded-lg border px-3 text-[13px] font-medium transition-all"
                    :class="
                        metric === option.value
                            ? 'border-lava/40 bg-lava/10 text-lava'
                            : 'border-border text-dim hover:text-white'
                    "
                    :aria-pressed="metric === option.value"
                    @click="metric = option.value"
                >
                    {{ option.label }}
                </button>
            </div>
            <p class="text-dim mt-1 text-xs">The widget toggles between views and O.</p>
        </div>
        <SettingsHomepageWidgetConfigStatsSharedTimezoneField v-model="tz" />
    </div>
</template>
