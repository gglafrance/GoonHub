import type { ShallowRef } from 'vue';
import type videojs from 'video.js';
import type { Scene } from '~/types/scene';

type Player = ReturnType<typeof videojs>;

interface WatchTrackingOptions {
    player: ShallowRef<Player | null>;
    scene: Ref<Scene | undefined>;
    viewThresholdSeconds?: number;
    saveDebounceMs?: number;
    completionThresholdSeconds?: number;
    // Record views and history without moving the resume position (Goon2gether lobbies)
    keepResume?: boolean;
}

/**
 * Composable for tracking scene watch time and recording views.
 */
export const useWatchTracking = (options: WatchTrackingOptions) => {
    const {
        player,
        scene,
        viewThresholdSeconds = 5,
        saveDebounceMs = 10000,
        completionThresholdSeconds = 5,
        keepResume = false,
    } = options;

    const { recordWatch } = useApiScenes();

    const hasRecordedView = ref(false);
    const cumulativeWatchTime = ref(0);
    const lastTimeUpdate = ref(0);
    const lastSaveTime = ref(0);

    const onTimeUpdate = () => {
        const currentTime = player.value?.currentTime() ?? 0;
        const delta = currentTime - lastTimeUpdate.value;

        // Only count forward progress (not seeking backwards)
        if (delta > 0 && delta < 2) {
            cumulativeWatchTime.value += delta;
        }
        lastTimeUpdate.value = currentTime;

        // Record view after threshold
        if (
            !hasRecordedView.value &&
            cumulativeWatchTime.value >= viewThresholdSeconds &&
            scene.value
        ) {
            hasRecordedView.value = true;
            recordViewEvent();
        }
    };

    const onPlay = () => {
        lastTimeUpdate.value = player.value?.currentTime() ?? 0;
    };

    const recordViewEvent = async () => {
        if (!scene.value) return;

        try {
            const currentTime = Math.floor(player.value?.currentTime() ?? 0);
            const duration = Math.floor(cumulativeWatchTime.value);
            await recordWatch(scene.value.id, duration, currentTime, false, keepResume);
        } catch {
            // Silently fail - view tracking is not critical
        }
    };

    const saveProgress = async (completed = false, force = false) => {
        if (!scene.value || !hasRecordedView.value) return;

        // Debounce saves unless forced (for unmount/beforeunload) or completed
        const now = Date.now();
        if (!force && !completed && now - lastSaveTime.value < saveDebounceMs) {
            return;
        }
        lastSaveTime.value = now;

        try {
            const currentTime = Math.floor(player.value?.currentTime() ?? 0);
            const duration = Math.floor(cumulativeWatchTime.value);
            await recordWatch(scene.value.id, duration, currentTime, completed, keepResume);
        } catch {
            // Silently fail
        }
    };

    const handleBeforeUnload = () => {
        if (!scene.value || !hasRecordedView.value) return;

        const currentTime = Math.floor(player.value?.currentTime() ?? 0);
        const duration = Math.floor(cumulativeWatchTime.value);
        const sceneDuration = scene.value.duration ?? 0;
        const completed =
            sceneDuration > 0 && currentTime >= sceneDuration - completionThresholdSeconds;

        // The cards shown next get this position right away (a read could reach the server
        // before this request)
        if (!keepResume) {
            useCardProgressStore().setLocal(
                scene.value.id,
                completed || currentTime <= 0 || sceneDuration <= 0
                    ? null
                    : { last_position: currentTime, duration: sceneDuration },
            );
        }

        // Use fetch with keepalive and credentials to include HTTP-only auth cookie
        fetch(`/api/v1/scenes/${scene.value.id}/watch`, {
            method: 'POST',
            keepalive: true,
            credentials: 'include',
            headers: {
                'Content-Type': 'application/json',
            },
            body: JSON.stringify({
                duration,
                position: currentTime,
                completed,
                ...(keepResume ? { keep_resume: true } : {}),
            }),
        }).catch(() => {
            // Silently fail - page is unloading anyway
        });
    };

    const onEnded = () => {
        if (!scene.value) return;
        // A clip shorter than the view threshold, played whole, counts as a view: it could
        // never be recorded otherwise (nor explored on the library map)
        const duration = scene.value.duration ?? 0;
        if (
            !hasRecordedView.value &&
            duration > 0 &&
            duration <= viewThresholdSeconds &&
            cumulativeWatchTime.value >= duration * 0.8
        ) {
            hasRecordedView.value = true;
        }
        saveProgress(true);
    };

    const setupTracking = () => {
        if (!player.value) return;

        player.value.on('play', onPlay);
        player.value.on('timeupdate', onTimeUpdate);
        player.value.on('ended', onEnded);

        window.addEventListener('beforeunload', handleBeforeUnload);
    };

    const cleanup = () => {
        if (player.value) {
            player.value.off('play', onPlay);
            player.value.off('timeupdate', onTimeUpdate);
            player.value.off('ended', onEnded);
        }
        window.removeEventListener('beforeunload', handleBeforeUnload);
        saveProgress(false, true);
    };

    // Continues a watch of the same scene started by another player (the mini-player handing
    // the scene back to the watch page): the view is not recorded again and the watched time
    // keeps growing in the same history entry
    const continueFrom = (state: { recordedView: boolean; watchedSeconds: number }) => {
        hasRecordedView.value = state.recordedView;
        cumulativeWatchTime.value = Math.max(0, state.watchedSeconds);
        lastTimeUpdate.value = player.value?.currentTime() ?? 0;
    };

    return {
        hasRecordedView,
        cumulativeWatchTime,
        setupTracking,
        cleanup,
        saveProgress,
        continueFrom,
    };
};
