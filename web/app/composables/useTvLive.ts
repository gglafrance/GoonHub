import type { useTvPlayer } from '~/composables/useTvPlayer';
import type { TvChatMessage } from '~/types/tv';

/**
 * Live side of the channel watched (docs/TV_CHANNELS.md): its chat and the reactions floating
 * over the video. The events come through the SSE stream once the server knows this tab is on
 * the channel (player.joined); the chat is read then, again when the stream was cut, or when a
 * heartbeat tells of a revision that did not come.
 */
export const useTvLive = (
    player: Pick<ReturnType<typeof useTvPlayer>, 'channel' | 'joined' | 'chatRev'>,
) => {
    const tv = useTvStore();
    const api = useApiTv();
    const perms = useMyPermissions();
    const jobStatus = useJobStatusStore();
    const { channel, joined, chatRev } = player;

    const chatOn = computed(
        () => !!channel.value?.chat_enabled && tv.status?.chat_enabled === true,
    );
    const reactionsOn = computed(
        () => !!channel.value?.reactions_enabled && tv.status?.reactions_enabled === true,
    );
    const canWrite = computed(() => perms.has('tv:chat'));
    const canReact = computed(() => perms.has('tv:react'));
    const canModerate = computed(() => perms.has('tv:moderate_chat'));

    const messages = shallowRef<TvChatMessage[]>([]);
    const loaded = ref(false);
    const error = ref('');
    /** Messages that came since the chat was last seen (setSeen) */
    const unread = ref(0);
    const deleted = new Set<number>();
    let seen = false;
    let rev = 0;
    let seq = 0;

    let errorTimer: ReturnType<typeof setTimeout> | null = null;
    const fail = (e: unknown, fallback: string) => {
        error.value = e instanceof Error ? e.message : fallback;
        if (errorTimer) clearTimeout(errorTimer);
        errorTimer = setTimeout(() => (error.value = ''), 5000);
    };

    const load = async () => {
        const id = joined.value;
        if (!id || !chatOn.value) return;
        const mine = ++seq;
        try {
            const res = await api.fetchTvChat(id);
            if (mine !== seq) return;
            messages.value = mergeTvChat(messages.value, res.messages, res.rev, deleted);
            rev = Math.max(rev, res.rev);
            loaded.value = true;
        } catch (e) {
            if (mine === seq) fail(e, 'The chat could not be loaded');
        }
    };

    const reset = () => {
        seq++;
        rev = 0;
        messages.value = [];
        deleted.clear();
        loaded.value = false;
        unread.value = 0;
        error.value = '';
    };
    watch(() => channel.value?.id, reset);
    watch(
        [joined, chatOn],
        () => {
            if (chatOn.value) void load();
            else reset();
        },
        { immediate: true },
    );
    watch(
        () => jobStatus.lastReconnectedAt,
        () => void load(),
    );
    // An event may be a moment behind the heartbeat
    let lateTimer: ReturnType<typeof setTimeout> | null = null;
    watch(chatRev, () => {
        if (lateTimer) clearTimeout(lateTimer);
        lateTimer = setTimeout(() => {
            if (loaded.value && chatRev.value > rev) void load();
        }, 1500);
    });

    const receive = (message: TvChatMessage) => {
        const known = messages.value.some((m) => m.id === message.id);
        messages.value = upsertTvMessage(messages.value, message, deleted);
        rev = Math.max(rev, message.rev);
        if (!known && !seen && !deleted.has(message.id)) unread.value++;
    };
    const forget = (id: number, at = 0) => {
        deleted.add(id);
        messages.value = messages.value.filter((m) => m.id !== id);
        rev = Math.max(rev, at);
    };

    // What floats over the video, spread over a moment
    const floaters = new Set<(key: string) => void>();
    const timers = new Set<ReturnType<typeof setTimeout>>();
    const float = (counts: Record<string, number>) => {
        if (document.hidden) return;
        for (const key of spreadReactions(counts)) {
            const timer = setTimeout(() => {
                timers.delete(timer);
                for (const add of floaters) add(key);
            }, Math.random() * 350);
            timers.add(timer);
        }
    };
    const onReaction = (add: (key: string) => void) => {
        floaters.add(add);
        return () => void floaters.delete(add);
    };

    const here = (data?: Record<string, unknown>) =>
        !!data && data.channel_id === channel.value?.id;
    const off = [
        onSSEEvent('tv:chat', ({ data }) => {
            if (here(data)) receive(data!.message as TvChatMessage);
        }),
        onSSEEvent('tv:chat_deleted', ({ data }) => {
            if (here(data)) forget(data!.id as number, data!.rev as number);
        }),
        onSSEEvent('tv:reactions', ({ data }) => {
            if (here(data)) float(data!.reactions as Record<string, number>);
        }),
    ];
    onScopeDispose(() => {
        seq++;
        off.forEach((stop) => stop());
        timers.forEach(clearTimeout);
        if (errorTimer) clearTimeout(errorTimer);
        if (lateTimer) clearTimeout(lateTimer);
    });

    /** Sends a message; false when it was refused (error says why). */
    const send = async (text: string): Promise<boolean> => {
        const id = channel.value?.id;
        if (!id) return false;
        try {
            const message = await api.sendTvChat(id, text);
            if (channel.value?.id === id) receive(message);
            return true;
        } catch (e) {
            fail(e, 'The message could not be sent');
            return false;
        }
    };

    const remove = async (message: TvChatMessage, mine: boolean) => {
        const id = channel.value?.id;
        if (!id) return;
        try {
            await api.deleteTvChat(id, message.id, !mine);
        } catch (e) {
            // gone already: as asked
            if ((e as { status?: number }).status !== 404) {
                fail(e, 'The message could not be deleted');
                return;
            }
        }
        if (channel.value?.id === id) forget(message.id);
    };

    const reactTo = async (messageId: number, key: string, add: boolean) => {
        const id = channel.value?.id;
        if (!id) return;
        try {
            const message = await api.reactToTvChat(id, messageId, key, add);
            if (channel.value?.id === id) receive(message);
        } catch (e) {
            fail(e, 'The reaction could not be sent');
        }
    };

    /** Floats a reaction for everyone; too many at once are dropped by the server. */
    const react = (key: string) => {
        if (channel.value) api.sendTvReaction(channel.value.id, key).catch(() => {});
    };

    const setSeen = (on: boolean) => {
        seen = on;
        if (on) unread.value = 0;
    };

    return {
        chatOn,
        reactionsOn,
        canWrite,
        canReact,
        canModerate,
        messages,
        loaded,
        error,
        unread,
        send,
        remove,
        reactTo,
        react,
        onReaction,
        setSeen,
    };
};
