import type { TvChannelNow, TvStatus } from '~/types/tv';
import type { TvClockSample } from '~/utils/tv';

const PREFS_KEY = 'goonhub:tv';

/**
 * TV channels (docs/TV_CHANNELS.md): whether there is a TV (the header entry, the page and the
 * homepage widget follow `enabled`), the channels with what is on, the clock of the server and
 * what this browser remembers (last channel, sound). Started by the header (HeaderLiveSources)
 * for users with tv:watch; the channels are only read while something shows them (`follow`).
 */
export const useTvStore = defineStore('tv', () => {
    const perms = useMyPermissions();
    const canWatch = computed(() => perms.has('tv:watch') && perms.has('scenes:view'));

    const status = ref<TvStatus | null>(null);
    const channels = ref<TvChannelNow[]>([]);
    const loaded = ref(false);
    const error = ref('');
    /** Bumped when the server says something changed: who shows a schedule reads it again */
    const version = ref(0);

    const enabled = computed(() => canWatch.value && status.value?.enabled === true);
    const canPersonal = computed(
        () => enabled.value && status.value!.personal_enabled && perms.has('tv:personal'),
    );

    // Clock: Date.now() corrected with the best measure of the server time
    let clock: TvClockSample | null = null;
    const now = () => Date.now() + (clock?.offset ?? 0);
    function noteClock(sample: TvClockSample) {
        clock = betterClock(clock, sample);
    }

    let statusSeq = 0;
    async function refreshStatus() {
        if (!canWatch.value) return;
        const mine = ++statusSeq;
        try {
            const res = await useApiTv().fetchTvStatus();
            if (mine !== statusSeq) return;
            noteClock(res.clock);
            status.value = res.data;
            error.value = '';
            if (!res.data.enabled) channels.value = [];
        } catch (e) {
            // unknown: as it was
            if (mine === statusSeq && !status.value)
                error.value = e instanceof Error ? e.message : 'The TV could not be loaded';
        }
    }

    let channelsSeq = 0;
    async function loadChannels() {
        if (!enabled.value) return;
        const mine = ++channelsSeq;
        try {
            const res = await useApiTv().fetchTvChannels();
            if (mine !== channelsSeq) return;
            noteClock(res.clock);
            channels.value = res.data.channels;
            loaded.value = true;
            error.value = '';
        } catch (e) {
            if (mine !== channelsSeq) return;
            error.value = e instanceof Error ? e.message : 'The channels could not be loaded';
        }
    }

    /** Live counts of viewers, by channel (the ones not given stay as they are). */
    function noteViewers(counts: Record<string, number>) {
        if (channels.value.some((c) => c.id in counts && c.viewers !== counts[c.id]))
            channels.value = channels.value.map((c) =>
                c.id in counts ? { ...c, viewers: counts[c.id] } : c,
            );
    }

    // What is on, kept up to date while a component follows it: read again when the first
    // programme shown is over, every minute at least
    const time = ref(Date.now());
    let followers = 0;
    let ticker: ReturnType<typeof setInterval> | null = null;
    let lastLoad = 0;

    function tick() {
        if (document.hidden) return;
        time.value = now();
        const age = Date.now() - lastLoad;
        const over = channels.value.some(
            (c) => c.now && new Date(c.now.ends_at).getTime() <= time.value,
        );
        if (age > 60_000 || (over && age > 5000)) {
            lastLoad = Date.now();
            void loadChannels();
        }
    }

    /** Keeps the channels up to date until the returned function is called. */
    function follow(): () => void {
        followers++;
        if (!ticker) {
            ticker = setInterval(tick, 1000);
            lastLoad = Date.now();
            time.value = now();
            void loadChannels();
        }
        let done = false;
        return () => {
            if (done) return;
            done = true;
            followers--;
            if (followers === 0 && ticker) {
                clearInterval(ticker);
                ticker = null;
            }
        };
    }
    watch(enabled, (on) => {
        if (on && followers > 0) void loadChannels();
    });

    async function refresh() {
        await refreshStatus();
        version.value++;
        if (followers > 0) await loadChannels();
    }

    // A change often comes with others (an administrator at work): read once. Spread over a
    // second or so, every client being told at the same time
    let timer: ReturnType<typeof setTimeout> | null = null;
    let unsubscribe: (() => void) | null = null;

    function start() {
        if (unsubscribe) return;
        const offViewers = onSSEEvent('tv:viewers', (e) =>
            noteViewers((e.data?.viewers ?? {}) as Record<string, number>),
        );
        const offChanged = onSSEEvent(TV_SSE_EVENT, () => {
            if (timer) clearTimeout(timer);
            timer = setTimeout(() => void refresh(), 300 + Math.random() * 1200);
        });
        unsubscribe = () => {
            offViewers();
            offChanged();
        };
        void refreshStatus();
    }

    function stop() {
        unsubscribe?.();
        unsubscribe = null;
        if (timer) clearTimeout(timer);
        timer = null;
        statusSeq++;
        channelsSeq++;
        status.value = null;
        channels.value = [];
        loaded.value = false;
    }

    // Remembered by this browser
    const lastChannel = ref<number | null>(null);
    const volume = ref(1);
    const muted = ref(false);
    /** Chat beside the screen (large windows) */
    const chatOpen = ref(import.meta.client && window.innerWidth >= 1536);
    try {
        const saved = JSON.parse(localStorage.getItem(PREFS_KEY) ?? '{}') as Record<
            string,
            unknown
        >;
        if (typeof saved.channel === 'number') lastChannel.value = saved.channel;
        if (typeof saved.volume === 'number') volume.value = Math.min(1, Math.max(0, saved.volume));
        muted.value = saved.muted === true;
        if (typeof saved.chat === 'boolean') chatOpen.value = saved.chat;
    } catch {
        // no storage, or something else in it
    }
    watch([lastChannel, volume, muted, chatOpen], () => {
        try {
            localStorage.setItem(
                PREFS_KEY,
                JSON.stringify({
                    channel: lastChannel.value,
                    volume: volume.value,
                    muted: muted.value,
                    chat: chatOpen.value,
                }),
            );
        } catch {
            // not remembered
        }
    });

    return {
        canWatch,
        canPersonal,
        enabled,
        status,
        channels,
        loaded,
        error,
        version,
        time,
        lastChannel,
        volume,
        muted,
        chatOpen,
        noteViewers,
        now,
        noteClock,
        refresh,
        refreshStatus,
        loadChannels,
        follow,
        start,
        stop,
    };
});
