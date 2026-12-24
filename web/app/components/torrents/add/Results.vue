<script setup lang="ts">
// Outcome of an add: one line per torrent.
import type { TorrentAddResult } from '~/types/torrents';

defineProps<{ results: TorrentAddResult[] }>();
</script>

<template>
    <ul class="border-border mt-4 space-y-1 border-t pt-3 text-xs">
        <li v-for="(r, i) in results" :key="i" class="flex items-start gap-1.5">
            <Icon
                :name="r.ok ? 'heroicons:check-circle' : 'heroicons:exclamation-circle'"
                size="14"
                :class="r.ok ? 'text-emerald' : 'text-lava'"
                class="mt-px shrink-0"
            />
            <span class="min-w-0">
                <NuxtLink v-if="r.id" :to="`/torrents/${r.id}`" class="text-white hover:underline">
                    {{ r.name || r.torrent_id }}
                </NuxtLink>
                <span v-else class="text-white">{{ r.name || r.torrent_id || r.magnet }}</span>
                <span v-if="r.error" class="text-lava block">{{ r.error }}</span>
            </span>
        </li>
    </ul>
</template>
