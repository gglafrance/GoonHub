<script setup lang="ts">
import type TvScreenComponent from '~/components/tv/Screen.vue';
import type { TvChannel } from '~/types/tv';

// The TV (docs/TV_CHANNELS.md): the screen, the channels, the actions on the video shown and the
// guide. It opens on the channel of the link (?ch=<number>), else the last one watched.
const tv = useTvStore();
const route = useRoute();
const router = useRouter();
const watchLater = useWatchLaterStore();
const { shortcutsVisible } = useCommandPalette();

const rootEl = ref<HTMLElement | null>(null);
const screenRef = ref<InstanceType<typeof TvScreenComponent> | null>(null);
const video = ref<HTMLVideoElement | null>(null);
const bindVideo = (el: unknown) => {
    video.value = el as HTMLVideoElement | null;
};

const sound = useTvSound(video);
const player = useTvPlayer(video, { onBlocked: () => sound.block(() => player.play()) });
const { channel, entry, scene, screen, live, time } = player;
const zap = useTvZapping(
    () => tv.channels,
    () => channel.value,
    (target) => void player.tune(target),
);

// Opening channel, then the one of the link when it changes

const linked = computed(() => {
    const n = Number(route.query.ch);
    return Number.isInteger(n) && n > 0 ? n : null;
});
watch(
    () => tv.channels,
    (channels) => {
        if (channel.value || screen.value === 'error') return;
        const first = initialChannel(channels, linked.value, tv.lastChannel);
        if (first) zap.go(first);
    },
    { immediate: true },
);
watch(linked, (number) => {
    if (number === null || number === channel.value?.number) return;
    zap.go(tv.channels.find((c) => c.number === number) ?? null);
});
watch(
    () => channel.value?.number,
    (number) => {
        if (number && number !== linked.value)
            void router.replace({ query: { ...route.query, ch: String(number) } });
    },
);
useHead({ title: () => (channel.value ? `${channel.value.name} - TV` : 'TV') });

// The channel shown is gone: another one
const retry = () => {
    const target = tv.channels.find((c) => c.id === (channel.value?.id ?? tv.lastChannel));
    const next = target ?? tv.channels[0];
    if (next) void player.tune(next);
};

// On small screens, the channels and the guide take turns under the screen
const panel = ref<'channels' | 'guide'>('channels');
const guideOn = computed(() => tv.status?.guide_enabled === true);
const select = (target: TvChannel) => {
    zap.go(target);
    rootEl.value?.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
};

const fullscreen = ref(false);
const toggleFullscreen = async () => {
    try {
        if (document.fullscreenElement) await document.exitFullscreen();
        else await rootEl.value?.requestFullscreen();
    } catch {
        // refused (iOS Safari has no element fullscreen): nothing to do
    }
};
const onFullscreenChange = () => {
    fullscreen.value = !!rootEl.value && document.fullscreenElement === rootEl.value;
};

// Keys that belong to what has the focus; a slider only keeps its left and right arrows
const keepsKey = (e: KeyboardEvent) => {
    const el = e.target;
    if (!(el instanceof HTMLElement)) return false;
    if (el instanceof HTMLInputElement && el.type === 'range')
        return e.key === 'ArrowLeft' || e.key === 'ArrowRight';
    return ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName) || el.isContentEditable;
};

const onKeydown = (e: KeyboardEvent) => {
    if (shortcutsVisible.value || e.defaultPrevented || keepsKey(e)) return;
    if (e.key.toLowerCase() === 'w' && !e.ctrlKey && !e.metaKey && !e.altKey) {
        if (scene.value && watchLater.canUse)
            watchLater.toggleScene(scene.value.id).catch(() => {});
        return;
    }
    const action = tvKeyAction(e);
    if (!action) return;
    // Enter and Space stay those of a focused button
    const pressed = e.target instanceof HTMLElement && e.target.closest('button, a');
    if (pressed && (e.key === 'Enter' || e.key === ' ')) return;
    e.preventDefault();
    if (action.kind !== 'digit' && action.kind !== 'zap') screenRef.value?.poke();
    switch (action.kind) {
        case 'zap':
            return zap.step(action.step);
        case 'digit':
            return zap.digit(action.digit);
        case 'confirm':
            return zap.confirm();
        case 'last':
            return zap.last();
        case 'toggle':
            return player.toggle();
        case 'seek':
            return player.seekBy(action.delta);
        case 'live':
            return player.backToLive();
        case 'restart':
            return player.restart();
        case 'mute':
            return sound.toggleMute();
        case 'volume':
            return sound.step(action.delta);
        case 'info':
            return screenRef.value?.showBanner();
        case 'fullscreen':
            return void toggleFullscreen();
        case 'help':
            if (document.fullscreenElement) void document.exitFullscreen().catch(() => {});
            shortcutsVisible.value = true;
    }
};

onMounted(() => {
    window.addEventListener('keydown', onKeydown);
    document.addEventListener('fullscreenchange', onFullscreenChange);
});
onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeydown);
    document.removeEventListener('fullscreenchange', onFullscreenChange);
});
</script>

<template>
    <!-- Small screens: one column. Large ones: the channels beside the screen, which gives its
         height to the row -->
    <div class="lg:grid lg:grid-cols-[minmax(0,1fr)_20rem] lg:gap-4">
        <div
            ref="rootEl"
            class="sticky top-[var(--app-header-h,0px)] z-20 -mx-4 aspect-video overflow-hidden
                bg-black sm:mx-0 sm:rounded-xl lg:static lg:aspect-auto
                lg:h-[min(calc(100dvh-var(--app-header-h,0px)-8rem),56rem)]"
        >
            <TvScreen
                ref="screenRef"
                :player="player"
                :sound="sound"
                :bind-video="bindVideo"
                :typed="zap.typed.value"
                :unknown="zap.unknown.value"
                :fullscreen="fullscreen"
                @step="zap.step"
                @fullscreen="toggleFullscreen"
                @retry="retry"
            />
        </div>

        <TvNowPlaying
            v-if="channel"
            class="mt-3 lg:col-span-2 lg:row-start-2 lg:mt-0"
            :channel="channel"
            :entry="entry"
            :scene="scene"
            :time="time"
            :live="live"
        />

        <!-- Small screens: the channels and the guide take turns -->
        <div v-if="guideOn" class="border-border mt-3 flex gap-1 border-b lg:hidden">
            <button
                v-for="p in ['channels', 'guide'] as const"
                :key="p"
                type="button"
                class="border-b-2 px-3 py-2 text-xs font-medium capitalize"
                :class="
                    panel === p
                        ? 'border-lava text-white'
                        : 'text-dim border-transparent hover:text-white'
                "
                :aria-pressed="panel === p"
                @click="panel = p"
            >
                {{ p }}
            </button>
        </div>
        <TvChannelList
            class="mt-2 lg:col-start-2 lg:row-start-1 lg:mt-0 lg:block lg:h-0 lg:min-h-full"
            :class="{ hidden: guideOn && panel !== 'channels' }"
            :channels="tv.channels"
            :current-id="channel?.id ?? null"
            :now="tv.time"
            @select="select"
        />
        <TvGuide
            v-if="guideOn"
            class="mt-3 lg:col-span-2 lg:row-start-3 lg:mt-2 lg:block"
            :class="{ hidden: panel !== 'guide' }"
            :current-id="channel?.id ?? null"
            @tune="select"
        />
    </div>
</template>
