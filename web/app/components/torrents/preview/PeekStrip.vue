<script setup lang="ts">
// The frames of a ready peek, in a horizontal strip (scrolls on phones); a click shows a frame
// larger, another click closes it.
import type { TorrentPeek } from '~/types/torrentPreview';

const props = withDefaults(
    defineProps<{ torrentId: number; index: number; peek: TorrentPeek; compact?: boolean }>(),
    { compact: false },
);

const open = ref<number | null>(null);
const frames = computed(() => Array.from({ length: props.peek.frames }, (_, i) => i));
const url = (n: number) =>
    torrentPeekFrameUrl(
        props.torrentId,
        props.index,
        n,
        props.peek.finished_at ?? props.peek.updated_at,
    );
</script>

<template>
    <div>
        <div class="flex gap-1 overflow-x-auto pb-1">
            <button
                v-for="n in frames"
                :key="n"
                type="button"
                class="border-border hover:border-lava/50 shrink-0 overflow-hidden rounded border"
                :class="compact ? 'h-10' : 'h-20 sm:h-24'"
                :aria-label="`Frame ${n + 1}`"
                @click="open = open === n ? null : n"
            >
                <img :src="url(n)" :alt="`Frame ${n + 1}`" loading="lazy" class="h-full w-auto" />
            </button>
        </div>
        <img
            v-if="open !== null"
            :src="url(open)"
            :alt="`Frame ${open + 1}`"
            class="border-border mt-1 max-h-[60vh] max-w-full cursor-zoom-out rounded border"
            @click="open = null"
        />
    </div>
</template>
