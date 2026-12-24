<script setup lang="ts">
import type { WorkerJob } from '~/types/workers';

defineProps<{
    jobs: WorkerJob[];
}>();

const { phaseLabel } = useJobFormatting();
</script>

<template>
    <ul class="border-border mt-4 space-y-2.5 border-t pt-3.5 text-[13px]">
        <li
            v-for="j in jobs"
            :key="j.job_id"
            class="flex flex-wrap items-center gap-x-3 gap-y-1 sm:flex-nowrap"
        >
            <span class="text-dim shrink-0 sm:w-28">{{ phaseLabel(j.phase) }}</span>
            <NuxtLink
                :to="`/watch/${j.scene_id}`"
                class="min-w-0 flex-1 truncate text-white underline-offset-2 hover:underline"
            >
                {{ j.scene_title || `Scene ${j.scene_id}` }}
            </NuxtLink>
            <span class="text-dim shrink-0">
                {{ j.stage || 'assigned'
                }}<template v-if="j.input_mode">, {{ j.input_mode }}</template
                ><template v-if="j.attempt">, try {{ j.attempt + 1 }}</template>
            </span>
            <span class="flex w-full items-center gap-2 sm:w-auto">
                <span class="h-1 flex-1 overflow-hidden rounded-full bg-white/8 sm:w-24">
                    <span
                        class="bg-emerald block h-full transition-all"
                        :style="{ width: `${j.progress}%` }"
                    />
                </span>
                <span class="text-dim w-9 text-right tabular-nums">{{ j.progress }}%</span>
            </span>
        </li>
    </ul>
</template>
