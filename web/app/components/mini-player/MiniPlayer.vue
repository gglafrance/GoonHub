<script setup lang="ts">
import type { MiniPlayerCorner } from '~/utils/miniPlayer';

// Floating mini-player (docs/MINI_PLAYER.md): the video of the watch page goes on in a corner
// when another page opens while it plays (account setting mini_player). The frame stays in the
// DOM so that the player element can move into it as the watch page unmounts. Draggable to any
// corner (remembered in localStorage), thrown off the screen sideways it closes. Hidden and
// paused on the pages that play their own video.
const store = useMiniPlayerStore();
const route = useRoute();
const router = useRouter();

const session = computed(() => store.session);
const visible = computed(() => !!session.value && !store.hidden);
const pb = useMiniPlayerPlayback(session);

const frameEl = ref<HTMLElement | null>(null);
const rootEl = ref<HTMLElement | null>(null);

onMounted(() => store.registerFrame(frameEl.value));
onBeforeUnmount(() => {
    store.registerFrame(null);
    store.close();
});

watch(
    () => route.path,
    (path) => store.setHidden(isMiniPlayerBlockedPath(path)),
    { immediate: true },
);

const aspectRatio = computed(() => miniPlayerAspect(session.value?.width, session.value?.height));
const notice = computed(() => session.value?.notice.value ?? null);

// Back to the watch page it was played on, at the current time
const returnRoute = computed(() => {
    const s = session.value;
    if (!s) return '/';
    return {
        path: s.route.path,
        query: miniPlayerReturnQuery(s.route.query, pb.currentTime.value),
    };
});
const expand = () => {
    const s = session.value;
    if (!s) return;
    const p = s.player;
    router.push({
        path: s.route.path,
        query: miniPlayerReturnQuery(s.route.query, p.isDisposed() ? 0 : (p.currentTime() ?? 0)),
    });
};
const close = () => store.close();
const next = () => {
    const to = session.value?.queue?.next?.to;
    if (to) router.push(to);
};

// --- Position: a corner, remembered per browser ---

const corner = ref<MiniPlayerCorner>(DEFAULT_MINI_PLAYER_CORNER);
onMounted(() => {
    try {
        corner.value = normalizeMiniPlayerCorner(localStorage.getItem(MINI_PLAYER_CORNER_KEY));
    } catch {
        // storage unavailable: the default corner
    }
});
const cornerClass = computed(() => {
    const [vertical, horizontal] = corner.value.split('-');
    return [
        vertical === 'top'
            ? 'top-[calc(var(--app-header-h)+0.75rem)]'
            : 'bottom-[calc(0.75rem+var(--app-bottom-clear))]',
        horizontal === 'left' ? 'left-3 sm:left-4' : 'right-3 sm:right-4',
    ];
});

// --- Drag (pointer), tap ---

const offset = reactive({ x: 0, y: 0 });
const dragging = ref(false);
let start: { x: number; y: number; onVideo: boolean } | null = null;
// Controls shown after a tap on a touch screen
const touchShown = ref(false);
let touchTimer: ReturnType<typeof setTimeout> | null = null;

const showTouchControls = () => {
    touchShown.value = true;
    if (touchTimer) clearTimeout(touchTimer);
    touchTimer = setTimeout(() => (touchShown.value = false), 3000);
};

const onPointerDown = (e: PointerEvent) => {
    if (e.button !== 0) return;
    const target = e.target as HTMLElement | null;
    if (target?.closest('button, a, input, [data-mini-no-drag]')) return;
    start = { x: e.clientX, y: e.clientY, onVideo: !!target?.closest('.mini-player-video') };
    rootEl.value?.setPointerCapture(e.pointerId);
};

const onPointerMove = (e: PointerEvent) => {
    if (!start) return;
    const dx = e.clientX - start.x;
    const dy = e.clientY - start.y;
    if (!dragging.value && Math.hypot(dx, dy) < MINI_PLAYER_DRAG_THRESHOLD) return;
    dragging.value = true;
    offset.x = dx;
    offset.y = dy;
};

// After a drop the player slides from where it was released to its corner (FLIP)
const settle = async (from: DOMRect) => {
    await nextTick();
    const el = rootEl.value;
    if (!el) return;
    const to = el.getBoundingClientRect();
    el.style.transition = 'none';
    el.style.transform = `translate(${from.left - to.left}px, ${from.top - to.top}px)`;
    void el.offsetWidth;
    el.style.transition = 'transform 220ms cubic-bezier(0.2, 0.8, 0.2, 1)';
    el.style.transform = '';
    setTimeout(() => {
        if (rootEl.value) rootEl.value.style.transition = '';
    }, 240);
};

const onPointerUp = (e: PointerEvent) => {
    if (!start) return;
    const onVideo = start.onVideo;
    start = null;
    if (!dragging.value) {
        // A tap on the video: play/pause, or on a touch screen show the controls first
        if (!onVideo) return;
        if (e.pointerType === 'mouse' || touchShown.value) pb.togglePlay();
        if (e.pointerType !== 'mouse') showTouchControls();
        return;
    }
    const el = rootEl.value;
    const rect = el?.getBoundingClientRect();
    dragging.value = false;
    offset.x = 0;
    offset.y = 0;
    if (!rect) return;
    const outcome = miniPlayerDragOutcome(rect, {
        width: window.innerWidth,
        height: window.innerHeight,
    });
    if (outcome.action === 'close') {
        close();
        return;
    }
    corner.value = outcome.corner;
    try {
        localStorage.setItem(MINI_PLAYER_CORNER_KEY, outcome.corner);
    } catch {
        // not remembered
    }
    settle(rect);
};

const onPointerCancel = () => {
    start = null;
    dragging.value = false;
    offset.x = 0;
    offset.y = 0;
};

const dragStyle = computed(() =>
    dragging.value ? { transform: `translate(${offset.x}px, ${offset.y}px)` } : undefined,
);

// --- Keyboard: Space / K toggle playback, unless the page has its own player or a dialog ---

const hasOtherPlayer = () =>
    Array.from(document.querySelectorAll('.video-js')).some((el) => !frameEl.value?.contains(el));

const onKeydown = (e: KeyboardEvent) => {
    if (!visible.value || e.defaultPrevented || e.repeat) return;
    if (!isMiniPlayerToggleKey(e) || isInteractiveKeyTarget(e.target)) return;
    if (document.querySelector('[aria-modal="true"]') || hasOtherPlayer()) return;
    e.preventDefault();
    pb.togglePlay();
};

// Another full player starting (a playlist page, a duplicate comparison) pauses this one
const onAnyPlay = (e: Event) => {
    const target = e.target as HTMLElement | null;
    if (!visible.value || !pb.playing.value || !(target instanceof HTMLVideoElement)) return;
    if (!target.closest('.video-js') || frameEl.value?.contains(target)) return;
    pb.pause();
};

onMounted(() => {
    window.addEventListener('keydown', onKeydown);
    document.addEventListener('play', onAnyPlay, true);
});
onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeydown);
    document.removeEventListener('play', onAnyPlay, true);
    if (touchTimer) clearTimeout(touchTimer);
});
</script>

<template>
    <div
        v-show="visible"
        ref="rootEl"
        class="mini-player border-border bg-panel/90 fixed z-[43] w-60 touch-none overflow-hidden
            rounded-xl border shadow-[0_12px_40px_rgba(0,0,0,0.65)] backdrop-blur-md select-none
            sm:w-88"
        :class="[cornerClass, dragging ? 'cursor-grabbing' : '']"
        :style="dragStyle"
        role="region"
        aria-label="Mini-player"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerCancel"
    >
        <div
            class="mini-player-video group relative cursor-pointer bg-black"
            :style="{ aspectRatio }"
        >
            <!-- The watch page player element moves in here -->
            <div ref="frameEl" class="mini-player-frame absolute inset-0" />
            <MiniPlayerControls
                v-if="session"
                :playing="pb.playing.value"
                :ended="pb.ended.value"
                :waiting="pb.waiting.value"
                :current-time="pb.currentTime.value"
                :duration="pb.duration.value"
                :notice="notice"
                :shown="touchShown"
                @toggle="pb.togglePlay()"
                @expand="expand"
                @close="close"
                @seek="pb.seek"
                @retry="session.retry()"
            />
        </div>
        <MiniPlayerBar
            v-if="session"
            :title="session.title"
            :to="returnRoute"
            :current-time="pb.currentTime.value"
            :duration="pb.duration.value"
            :volume="pb.volume.value"
            :muted="pb.muted.value"
            :queue="session.queue"
            :ended="pb.ended.value"
            @expand="expand"
            @toggle-mute="pb.toggleMute()"
            @volume="pb.setVolume"
            @next="next"
        />
    </div>
</template>

<style>
/* The video.js player of the watch page, moved in: only the video shows (the controls are the
   mini-player's own) */
.mini-player-frame .video-js {
    width: 100% !important;
    height: 100% !important;
    padding-top: 0 !important;
    background: #000;
}

.mini-player-frame .video-js .vjs-tech {
    object-fit: contain;
    pointer-events: none;
}

.mini-player-frame .video-js > :not(.vjs-tech) {
    display: none !important;
}
</style>
