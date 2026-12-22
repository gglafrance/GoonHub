<script setup lang="ts">
import type { TvScreen } from '~/composables/useTvPlayer';
import type { TvChannel, TvEntry } from '~/types/tv';

// What the TV screen shows when there is no video: between two programmes (the bumper, or a
// black screen when the instance turned it off), off air, a video that is gone, an error.
const props = defineProps<{
    screen: TvScreen;
    channel: TvChannel | null;
    next: TvEntry | null;
    now: number;
    bumper: boolean;
}>();

const emit = defineEmits<{ retry: [] }>();

const left = computed(() =>
    props.next ? Math.ceil((new Date(props.next.starts_at).getTime() - props.now) / 1000) : 0,
);
const content = computed(() => {
    switch (props.screen) {
        case 'gap':
            return { title: 'Up next', text: props.next ? entryTitle(props.next) : '' };
        case 'offair':
            return {
                title: 'Off air',
                text: props.next
                    ? `Back at ${formatAirTime(props.next.starts_at)}: ${entryTitle(props.next)}`
                    : 'This channel has nothing to show for now.',
            };
        case 'unavailable':
            return {
                title: 'This programme is no longer available',
                text: 'Another one takes its place in a moment.',
            };
        case 'error':
            return { title: 'This channel could not be loaded', text: '' };
        default:
            return null;
    }
});
const shown = computed(() => props.screen !== 'gap' || props.bumper);
</script>

<template>
    <div class="absolute inset-0 flex flex-col items-center justify-center gap-3 bg-black p-4">
        <Icon
            v-if="screen === 'loading' || screen === 'idle'"
            name="svg-spinners:90-ring-with-bg"
            size="28"
            class="text-white/70"
        />
        <template v-else-if="content && shown">
            <TvChannelLogo v-if="channel" :channel="channel" :size="72" />
            <div class="max-w-md text-center">
                <p class="text-xs text-white/60">{{ channel?.name }}</p>
                <p class="mt-1 text-lg font-semibold text-white">{{ content.title }}</p>
                <p v-if="content.text" class="mt-1 text-sm text-white/70">{{ content.text }}</p>
                <p
                    v-if="screen === 'gap' && left > 0"
                    class="mt-2 font-mono text-sm text-white/50 tabular-nums"
                >
                    {{ left < 60 ? `in ${left} s` : `at ${formatAirTime(next!.starts_at)}` }}
                </p>
            </div>
            <button
                v-if="screen === 'error'"
                type="button"
                class="bg-lava hover:bg-lava-glow text-on-lava rounded-lg px-3 py-1.5 text-xs
                    font-semibold"
                @click.stop="emit('retry')"
            >
                Try again
            </button>
        </template>
    </div>
</template>
