<script setup lang="ts">
import type { RouteLocationRaw } from 'vue-router';
import type { MiniPlayerQueue } from '~/utils/miniPlayer';

// Strip under the mini-player video: the title (back to the scene), the time, the queue played
// from, the volume and the next item of the queue.
const props = defineProps<{
    title: string;
    to: RouteLocationRaw;
    currentTime: number;
    duration: number;
    volume: number;
    muted: boolean;
    queue: MiniPlayerQueue | null;
    ended: boolean;
}>();

const emit = defineEmits<{
    expand: [];
    toggleMute: [];
    volume: [value: number];
    next: [];
}>();

const { formatDuration } = useFormatter();

const volumeIcon = computed(() => {
    if (props.muted || props.volume === 0) return 'heroicons:speaker-x-mark';
    return 'heroicons:speaker-wave';
});

const onVolumeInput = (e: Event) => {
    emit('volume', Number((e.target as HTMLInputElement).value) / 100);
};
</script>

<template>
    <div class="flex items-center gap-1.5 px-2.5 py-1.5">
        <div class="min-w-0 flex-1">
            <NuxtLink
                :to="to"
                class="hover:text-lava block truncate text-xs font-medium text-white
                    transition-colors"
                :title="title"
                @click.prevent="emit('expand')"
            >
                {{ title }}
            </NuxtLink>
            <div class="text-dim flex min-w-0 items-center gap-1 font-mono text-[10px]">
                <span class="shrink-0">
                    {{ formatDuration(currentTime) }} / {{ formatDuration(duration) }}
                </span>
                <span v-if="queue" class="truncate font-sans">· {{ queue.name }}</span>
            </div>
        </div>

        <div class="group/vol flex shrink-0 items-center">
            <input
                type="range"
                min="0"
                max="100"
                step="5"
                :value="muted ? 0 : Math.round(volume * 100)"
                class="accent-lava hidden w-0 opacity-0 transition-all group-hover/vol:w-16
                    group-hover/vol:opacity-100 focus:w-16 focus:opacity-100 sm:block"
                aria-label="Volume"
                @input="onVolumeInput"
            />
            <button
                type="button"
                class="text-dim flex h-7 w-7 items-center justify-center rounded-md
                    transition-colors hover:bg-white/5 hover:text-white"
                :title="muted ? 'Unmute' : 'Mute'"
                :aria-label="muted ? 'Unmute' : 'Mute'"
                @click="emit('toggleMute')"
            >
                <Icon :name="volumeIcon" size="15" />
            </button>
        </div>

        <button
            v-if="queue?.next"
            type="button"
            class="flex h-7 shrink-0 items-center justify-center rounded-md transition-colors"
            :class="
                ended
                    ? `bg-lava/15 text-lava border-lava/40 gap-1 border px-2 text-[11px]
                        font-medium`
                    : 'text-dim w-7 hover:bg-white/5 hover:text-white'
            "
            :title="`Next: ${queue.next.title}`"
            :aria-label="`Next: ${queue.next.title}`"
            @click="emit('next')"
        >
            <Icon name="heroicons:forward-solid" size="14" />
            <span v-if="ended">Next</span>
        </button>
    </div>
</template>
