<script setup lang="ts">
// One health item: the torrent (link to its page) and the file, or an orphan file (with its
// scene when it is one of the library).
import type { TorrentHealthItem } from '~/types/torrentOps';

defineProps<{ item: TorrentHealthItem; selectable: boolean; selected: boolean }>();
const emit = defineEmits<{ toggle: [] }>();
const { formatSize } = useFormatter();
</script>

<template>
    <div
        class="border-border flex items-start gap-2 border-b px-3 py-2 text-xs last:border-b-0
            hover:bg-white/[0.02]"
    >
        <input
            v-if="selectable"
            type="checkbox"
            class="accent-lava mt-0.5 h-3.5 w-3.5 shrink-0"
            :checked="selected"
            :aria-label="`Select ${item.file ?? item.name ?? item.key}`"
            @change="emit('toggle')"
        />
        <div class="min-w-0 flex-1">
            <template v-if="item.kind === 'orphans'">
                <div class="truncate font-mono text-[11px] text-white" :title="item.local_path">
                    {{ item.local_path }}
                </div>
                <div class="text-dim flex flex-wrap gap-x-3 text-[11px]">
                    <span v-if="item.size !== undefined">{{ formatSize(item.size) }}</span>
                    <span v-if="item.since">
                        modified <UiFormattedDate :datetime="item.since" />
                    </span>
                    <NuxtLink
                        v-if="item.scene_id"
                        :to="`/watch/${item.scene_id}`"
                        class="text-lava hover:underline"
                    >
                        In the library
                    </NuxtLink>
                </div>
            </template>
            <template v-else>
                <NuxtLink
                    v-if="item.id"
                    :to="`/torrents/${item.id}`"
                    class="block truncate text-white hover:underline"
                    :title="item.name"
                >
                    {{ item.name }}
                </NuxtLink>
                <div v-if="item.file" class="text-muted truncate text-[11px]" :title="item.file">
                    {{ item.file }}
                </div>
                <div class="text-dim flex flex-wrap gap-x-3 text-[11px]">
                    <span v-if="item.state">{{ torrentStateLabel(item.state) }}</span>
                    <span v-if="item.detail">{{ item.detail }}</span>
                    <span v-if="item.size !== undefined">{{ formatSize(item.size) }}</span>
                    <span
                        v-if="item.local_path"
                        class="truncate font-mono"
                        :title="item.local_path"
                    >
                        {{ item.local_path }}
                    </span>
                </div>
            </template>
        </div>
    </div>
</template>
