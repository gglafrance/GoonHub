import type { TvEditorScope } from '~/composables/api/useApiTv';
import type { TvChannelBody, TvEditorChannel, TvEditorResponse } from '~/types/tv';

/**
 * Channels of an editor (docs/TV_CHANNELS.md): those of the instance or the user's own, with the
 * actions of the list. Each action shows its result at once; `error` holds the last failure.
 */
export const useTvChannelEditor = (scope: TvEditorScope) => {
    const api = useApiTv().editor(scope);
    const tv = useTvStore();

    const data = shallowRef<TvEditorResponse | null>(null);
    const error = ref('');
    /** Channel an action runs on (0: another action), null for none */
    const busy = ref<number | null>(null);

    const channels = computed(() => data.value?.channels ?? []);
    const full = computed(() => !!data.value && channels.value.length >= data.value.max_channels);

    const setChannels = (next: TvEditorChannel[]) => {
        if (data.value) data.value = { ...data.value, channels: next };
    };
    const put = (channel: TvEditorChannel) => {
        const known = channels.value.some((c) => c.id === channel.id);
        setChannels(
            known
                ? channels.value.map((c) => (c.id === channel.id ? channel : c))
                : [...channels.value, channel],
        );
    };

    const load = async () => {
        try {
            data.value = await api.list();
            error.value = '';
        } catch (e) {
            error.value = e instanceof Error ? e.message : 'The channels could not be loaded';
        }
    };

    /** Runs an action; null when it failed (the list is then read again). */
    const run = async <T>(id: number, action: () => Promise<T>): Promise<T | null> => {
        if (busy.value !== null) return null;
        busy.value = id;
        error.value = '';
        try {
            return await action();
        } catch (e) {
            const message = e instanceof Error ? e.message : 'That did not work';
            await load();
            error.value = message;
            return null;
        } finally {
            busy.value = null;
        }
    };
    const change = (id: number, action: () => Promise<TvEditorChannel>) =>
        run(id, async () => {
            const channel = await action();
            put(channel);
            return channel;
        });

    const update = (id: number, body: TvChannelBody) => change(id, () => api.update(id, body));
    const duplicate = (id: number) => change(id, () => api.duplicate(id));
    const regenerate = (id: number) => change(id, () => api.regenerate(id));
    const addTemplate = (key: string) => change(0, () => api.fromTemplate(key));
    const remove = (id: number) =>
        run(id, async () => {
            await api.remove(id);
            setChannels(channels.value.filter((c) => c.id !== id));
        });

    const order = (ids: number[], renumber = false) =>
        run(0, async () => setChannels((await api.order(ids, renumber)).channels));
    const move = (from: number, to: number) => {
        if (to < 0 || to >= channels.value.length) return;
        const next = [...channels.value];
        const [moved] = next.splice(from, 1);
        if (!moved) return;
        next.splice(to, 0, moved);
        setChannels(next);
        void order(next.map((c) => c.id));
    };
    const renumber = () =>
        order(
            channels.value.map((c) => c.id),
            true,
        );

    // Someone else changed something, or a schedule was made
    watch(
        () => tv.version,
        () => {
            if (busy.value === null) void load();
        },
    );
    onMounted(load);

    return {
        data,
        channels,
        full,
        error,
        busy,
        put,
        update,
        duplicate,
        regenerate,
        addTemplate,
        remove,
        move,
        renumber,
    };
};
