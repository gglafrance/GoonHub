<script setup lang="ts">
// Result of an action, or something to know before changing a setting.
const props = defineProps<{ tone?: 'success' | 'error' | 'warning' | 'info'; message?: string }>();
const TONES = {
    success: ['border-emerald/25 bg-emerald/8 text-emerald', 'heroicons:check-circle'],
    error: ['border-lava/30 bg-lava/8 text-lava', 'heroicons:exclamation-circle'],
    warning: [
        'border-amber-400/25 bg-amber-400/8 text-amber-300',
        'heroicons:exclamation-triangle',
    ],
    info: ['border-border bg-white/[0.03] text-muted', 'heroicons:information-circle'],
} as const;
const look = computed(() => TONES[props.tone ?? 'info']);
</script>

<template>
    <div
        :role="tone === 'error' ? 'alert' : 'status'"
        class="flex items-start gap-2.5 rounded-lg border px-3.5 py-2.5 text-[13px]"
        :class="look[0]"
    >
        <Icon :name="look[1]" size="17" class="mt-px shrink-0" />
        <div class="min-w-0 flex-1">
            <slot>{{ message }}</slot>
        </div>
    </div>
</template>
