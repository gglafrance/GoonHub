import type { TvChannel, TvChannelNow } from '~/types/tv';

const DIGITS_MS = 1500;

/**
 * Changing channel on the TV page (docs/TV_CHANNELS.md): one up or down, the number typed on the
 * keyboard (at once when no other channel starts with it), the one watched before. `tune` starts
 * the channel.
 */
export const useTvZapping = (
    channels: () => readonly TvChannelNow[],
    current: () => TvChannel | null,
    tune: (channel: TvChannel) => void,
) => {
    /** Digits typed so far, shown on the screen */
    const typed = ref('');
    /** No channel has the number typed */
    const unknown = ref(false);
    let previous: number | null = null;
    let timer: ReturnType<typeof setTimeout> | null = null;

    const clear = () => {
        if (timer) clearTimeout(timer);
        timer = null;
        typed.value = '';
        unknown.value = false;
    };

    const go = (target: TvChannel | null) => {
        clear();
        const from = current();
        if (!target || target.id === from?.id) return;
        if (from) previous = from.id;
        tune(target);
    };

    const step = (by: number) => go(stepChannel(channels(), current()?.id ?? null, by));

    const last = () => go(channels().find((c) => c.id === previous) ?? null);

    const confirm = () => {
        if (!typed.value) return;
        const target = channelByNumber(channels(), typed.value);
        if (target) {
            go(target);
            return;
        }
        unknown.value = true;
        if (timer) clearTimeout(timer);
        timer = setTimeout(clear, DIGITS_MS);
    };

    const digit = (d: string) => {
        typed.value = pushChannelDigit(unknown.value ? '' : typed.value, d);
        unknown.value = false;
        if (timer) clearTimeout(timer);
        if (!typed.value) return;
        if (moreDigitsPossible(channels(), typed.value)) timer = setTimeout(confirm, DIGITS_MS);
        else confirm();
    };

    onBeforeUnmount(clear);

    return { typed, unknown, go, step, last, digit, confirm };
};
