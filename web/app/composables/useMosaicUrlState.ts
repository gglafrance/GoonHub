// Delay before the state is written to the URL (volume sliders move many times per second)
const URL_WRITE_DELAY_MS = 300;

/**
 * Keeps an unsaved mosaic (the draft page, docs/MOSAIC.md "URL state") in the URL: `t` (tiles),
 * `a` (sound per tile), `mv` (master volume), `f` (big tile) and `l` (`grid`; absent: the smart
 * layout), so that it can be bookmarked
 * and shared. Back and forward re-read the URL; tiles whose source did not change keep playing.
 */
export const useMosaicUrlState = (mosaic: ReturnType<typeof useMosaic>) => {
    const route = useRoute();
    const patch = useUrlQueryPatch();
    const { tiles, master, focusIndex, layout } = mosaic;
    // The page's own path: a route change to another page is not a new state
    const path = route.path;

    const serialized = computed(() => ({
        t: serializeMosaicSources(tiles.value.map((t) => t.source)),
        a: serializeMosaicAudio(tiles.value.map((t) => t.audio)),
        mv: serializeMasterVolume(master.value),
        f: serializeMosaicFocus(focusIndex.value),
        l: serializeMosaicLayout(layout.value),
    }));
    const urlState = () => ({
        t: serializeMosaicSources(parseMosaicSources(queryString(route.query.t))),
        a: queryString(route.query.a),
        mv: queryString(route.query.mv),
        f: queryString(route.query.f),
        l: serializeMosaicLayout(normalizeMosaicLayout(queryString(route.query.l))),
    });
    const sameState = (a: Record<string, string>, b: Record<string, string>) =>
        a.t === b.t && a.a === b.a && a.mv === b.mv && a.f === b.f && a.l === b.l;

    const readUrl = () => {
        const sources = parseMosaicSources(queryString(route.query.t));
        mosaic.applyState({
            sources,
            audios: parseMosaicAudio(queryString(route.query.a), sources.length),
            master: parseMasterVolume(queryString(route.query.mv)),
            focus: parseMosaicFocus(queryString(route.query.f), sources.length),
            layout: normalizeMosaicLayout(queryString(route.query.l)),
        });
    };

    let writeTimer: ReturnType<typeof setTimeout> | null = null;
    const writeUrl = () => {
        writeTimer = null;
        if (route.path !== path) return;
        const s = serialized.value;
        if (sameState(s, urlState())) return;
        patch({
            t: s.t || undefined,
            a: s.a || undefined,
            mv: s.mv || undefined,
            f: s.f || undefined,
            l: s.l || undefined,
        });
    };
    watch(serialized, () => {
        if (writeTimer) clearTimeout(writeTimer);
        writeTimer = setTimeout(writeUrl, URL_WRITE_DELAY_MS);
    });
    // Back/forward, or a link to the mosaic while on it
    watch(
        () => route.query,
        () => {
            if (writeTimer || route.path !== path) return;
            if (!sameState(serialized.value, urlState())) readUrl();
        },
    );
    onBeforeUnmount(() => {
        if (writeTimer) clearTimeout(writeTimer);
    });

    readUrl();
};
