import type videojs from 'video.js';
import type { MiniPlayerHandoff, MiniPlayerSession } from '~/composables/useMiniPlayerSession';

type Player = ReturnType<typeof videojs>;

/**
 * Floating mini-player (docs/MINI_PLAYER.md): the scene handed over by the watch page when it is
 * left while playing (account setting mini_player), shown by components/mini-player/MiniPlayer.vue.
 * One session at a time; a watch page of the same scene takes it back (takeOver), closing it
 * releases the stream. Closed on logout and when the account changes.
 */
export const useMiniPlayerStore = defineStore('miniPlayer', () => {
    const settingsStore = useSettingsStore();
    const authStore = useAuthStore();
    const router = useRouter();

    const session = shallowRef<MiniPlayerSession | null>(null);
    // Hidden and paused while a page that plays its own video is open
    const hidden = ref(false);
    // Whether it played when it was hidden (a watch page of its scene goes on playing)
    let playingBeforeHide = false;
    // Element the player moves into, registered by the MiniPlayer component
    let frame: HTMLElement | null = null;
    let minimizeRequestedAt = 0;

    function registerFrame(el: HTMLElement | null) {
        frame = el;
    }

    /** The minimize button of the watch page: the page left next opens the mini-player. */
    function requestMinimize() {
        minimizeRequestedAt = Date.now();
    }

    /** Whether a watch page player being left now goes on in the mini-player. */
    function shouldOpen(p: Player): boolean {
        if (!frame || p.isDisposed()) return false;
        return canOpenMiniPlayer({
            enabled: settingsStore.miniPlayer,
            authenticated: authStore.isAuthenticated,
            playing: !p.paused() && !p.ended(),
            forced: Date.now() - minimizeRequestedAt < MINI_PLAYER_MINIMIZE_WINDOW_MS,
            destination: router.currentRoute.value.path,
        });
    }

    /** Shows a session handed over by ScenePlayer: its player element moves into the frame. */
    function open(next: MiniPlayerSession) {
        close();
        minimizeRequestedAt = 0;
        const p = next.player;
        const wasPlaying = !p.paused();
        session.value = markRaw(next);
        hidden.value = false;
        if (frame) moveElementInto(frame, p.el());
        // A browser without Element.moveBefore may pause the video during the move
        if (wasPlaying) {
            setTimeout(() => {
                if (session.value === next && !hidden.value && p.paused() && !p.isDisposed()) {
                    p.play()?.catch(() => {});
                }
            }, 0);
        }
    }

    /**
     * A watch page player opens: it ends the mini-player, and gets where it was when it played
     * the same stream (time, play state, volume, the watch in progress).
     */
    function takeOver(sceneUrl: string): MiniPlayerHandoff | null {
        const s = session.value;
        if (!s) return null;
        const state = s.handoff();
        if (hidden.value) state.playing = playingBeforeHide;
        close();
        return s.sceneUrl === sceneUrl ? state : null;
    }

    /** Ends the session: position saved, stream released, player disposed. */
    function close() {
        const s = session.value;
        if (!s) return;
        session.value = null;
        hidden.value = false;
        playingBeforeHide = false;
        s.stop();
    }

    /** Hides (and pauses) the mini-player on the pages that play their own video, or shows it. */
    function setHidden(value: boolean) {
        const s = session.value;
        if (!s || value === hidden.value) {
            hidden.value = value && !!s;
            return;
        }
        hidden.value = value;
        if (value) {
            playingBeforeHide = !s.player.paused() && !s.player.ended();
            s.player.pause();
            s.suspend();
        } else {
            s.resume();
        }
    }

    // Per account, and nothing plays once signed out
    watch([() => authStore.isAuthenticated, () => authStore.user?.id], () => close());

    return {
        session,
        hidden,
        registerFrame,
        requestMinimize,
        shouldOpen,
        open,
        takeOver,
        close,
        setHidden,
    };
});
