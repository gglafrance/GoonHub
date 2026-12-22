<script setup lang="ts">
import type { StoragePathHealth } from '~/types/libraryHealth';

defineProps<{
    paths: StoragePathHealth[];
}>();

const { formatSize } = useFormatter();
</script>

<template>
    <SettingsSection
        title="Folders"
        description="Size of the scenes known by GoonHub, and space left on each disk."
    >
        <p v-if="paths.length === 0" class="text-dim px-5 py-6 text-center text-sm">
            No folder yet
        </p>
        <template v-else>
            <div v-for="path in paths" :key="path.id ?? 'none'" class="px-4 py-4 sm:px-5">
                <div class="flex items-start justify-between gap-3">
                    <div class="min-w-0">
                        <div class="text-sm font-medium text-white">{{ path.name }}</div>
                        <code v-if="path.path" class="text-dim mt-0.5 block text-[13px] break-all">
                            {{ path.path }}
                        </code>
                        <p v-else class="text-dim mt-1 text-[13px]">
                            Scenes outside the folders above
                        </p>
                    </div>
                    <div class="shrink-0 text-right text-[13px]">
                        <div class="text-white tabular-nums">
                            {{ path.scene_count.toLocaleString() }} scenes
                        </div>
                        <div class="text-dim tabular-nums">
                            {{ formatSize(path.total_size) }}
                        </div>
                    </div>
                </div>

                <div v-if="path.disk_usage" class="mt-2.5 flex items-center gap-3">
                    <div class="bg-void h-1.5 flex-1 overflow-hidden rounded-full">
                        <div
                            class="h-full rounded-full transition-all"
                            :class="path.disk_usage.used_pct > 90 ? 'bg-lava' : 'bg-emerald'"
                            :style="{ width: `${Math.min(path.disk_usage.used_pct, 100)}%` }"
                        />
                    </div>
                    <span class="text-dim text-xs whitespace-nowrap tabular-nums">
                        {{ formatSize(path.disk_usage.free_bytes) }} free of
                        {{ formatSize(path.disk_usage.total_bytes) }} ({{
                            path.disk_usage.used_pct.toFixed(1)
                        }}% used)
                    </span>
                </div>
                <p v-else-if="path.id !== null" class="text-lava/80 mt-2 text-xs">
                    Disk usage unavailable: the path could not be read
                </p>
            </div>
        </template>
    </SettingsSection>
</template>
