<script setup lang="ts">
import type { TvChannel, TvChannelNow } from '~/types/tv';

// Channels of the TV with what is on now and next. The one being watched is kept in view.
const props = defineProps<{
    channels: TvChannelNow[];
    currentId: number | null;
    /** Time of the server, ms */
    now: number;
}>();

const emit = defineEmits<{ select: [channel: TvChannel] }>();

const listEl = ref<HTMLElement | null>(null);

// Scrolls the list only, never the page
watch(
    () => [props.currentId, props.channels.length] as const,
    async () => {
        await nextTick();
        const list = listEl.value;
        const row = list?.querySelector<HTMLElement>('[aria-current="true"]');
        if (!list || !row || list.scrollHeight <= list.clientHeight) return;
        const box = list.getBoundingClientRect();
        const at = row.getBoundingClientRect();
        if (at.top < box.top || at.bottom > box.bottom)
            list.scrollTop += at.top - box.top - (box.height - at.height) / 2;
    },
    { immediate: true },
);
</script>

<template>
    <ul ref="listEl" class="space-y-1 lg:overflow-y-auto">
        <li v-for="c in channels" :key="c.id">
            <button
                type="button"
                class="flex w-full items-center gap-3 rounded-lg p-2 text-left transition-colors"
                :class="c.id === currentId ? 'bg-lava/15' : 'hover:bg-white/5'"
                :aria-current="c.id === currentId"
                @click="emit('select', c)"
            >
                <span class="text-dim w-7 shrink-0 text-right font-mono text-sm tabular-nums">
                    {{ c.number }}
                </span>
                <TvChannelLogo :channel="c" :size="36" />
                <span class="min-w-0 flex-1">
                    <span class="flex items-center gap-2">
                        <span class="truncate text-xs font-semibold text-white">{{ c.name }}</span>
                        <span
                            v-if="c.viewers"
                            class="text-dim flex shrink-0 items-center gap-0.5 text-[10px]"
                            :title="`${c.viewers} watching`"
                        >
                            <Icon name="heroicons:eye" size="11" />
                            {{ c.viewers }}
                        </span>
                    </span>
                    <span class="text-muted block truncate text-[11px]">
                        {{ entryTitle(c.now) }}
                    </span>
                    <span v-if="c.now" class="mt-1 block h-0.5 overflow-hidden rounded bg-white/10">
                        <span
                            class="bg-lava/80 block h-full"
                            :style="{ width: `${entryProgress(c.now, now) * 100}%` }"
                        />
                    </span>
                    <span v-if="c.next" class="text-dim mt-1 block truncate text-[10px]">
                        {{ formatAirTime(c.next.starts_at) }} {{ entryTitle(c.next) }}
                    </span>
                </span>
            </button>
        </li>
    </ul>
</template>
