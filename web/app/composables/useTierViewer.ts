import type { InjectionKey } from 'vue';
import type { ViewerScope } from '~/utils/tierViewer';
import type { TierListEditor } from './useTierListEditor';

/**
 * What the viewer of a tier list shows (docs/TIER_LISTS.md, "Viewer"). The URL holds it
 * (?item=<id>, &play=all or tier-<key> while a tier or the list plays): the Back button closes
 * the viewer, and Back from the watch page opens it again. The order is the one of when it
 * opened, whatever is moved meanwhile.
 */
export function useTierViewer(editor: TierListEditor) {
    const route = useRoute();
    const router = useRouter();
    const patchQuery = useUrlQueryPatch();
    const prefs = useTierListPrefs();
    const { items, tiers } = editor;

    const itemId = computed(() => queryPositiveInt(route.query.item, 0));
    const scope = computed(() => parseScope(queryString(route.query.play), tiers.value));
    const item = computed(() => items.value.find((i) => i.id === itemId.value) ?? null);
    const isOpen = computed(() => item.value !== null);

    const sequence = shallowRef<number[]>([]);
    /** Goes on by itself: always while something plays, else as the user left it */
    const playing = ref(false);
    const autoNext = computed({
        get: () => playing.value || prefs.autoNext,
        set: (on) => {
            playing.value = false;
            prefs.autoNext = on;
        },
    });

    watch(
        [isOpen, () => scopeQuery(scope.value)],
        ([open]) => {
            if (!open) {
                sequence.value = [];
                return;
            }
            // Opened from the page: the sequence is already there. From the URL: made here
            if (!sequence.value.includes(itemId.value)) {
                const ids = scopeIds(scope.value, tiers.value, items.value);
                // Moved out of the tier it played from: go through everything
                sequence.value = ids.includes(itemId.value)
                    ? ids
                    : scopeIds({ kind: 'browse' }, tiers.value, items.value);
                playing.value = scope.value.kind !== 'browse';
            }
        },
        { immediate: true },
    );

    function show(id: number, ids: number[], next: ViewerScope, play: boolean) {
        sequence.value = ids;
        playing.value = play;
        void router.push({
            query: { ...route.query, item: String(id), play: scopeQuery(next) || undefined },
            hash: route.hash,
        });
    }

    const open = (id: number) => {
        const browse: ViewerScope = { kind: 'browse' };
        show(id, scopeIds(browse, tiers.value, items.value), browse, false);
    };
    /** Plays a tier or the whole list from its first item, one after the other. */
    const play = (next: ViewerScope) => {
        const ids = scopeIds(next, tiers.value, items.value);
        if (ids.length) show(ids[0]!, ids, next, true);
    };
    /** Plays some items (the selection), in the order of the list. */
    const playItems = (ids: number[]) => {
        if (ids.length) show(ids[0]!, ids, { kind: 'browse' }, true);
    };

    const known = (id: number) => items.value.some((i) => i.id === id);
    const nextId = computed(() => stepInSequence(sequence.value, known, itemId.value, 1));
    const previousId = computed(() => stepInSequence(sequence.value, known, itemId.value, -1));
    const upNext = computed(() => {
        const at = sequence.value.indexOf(itemId.value);
        if (at < 0) return [];
        const byId = new Map(items.value.map((i) => [i.id, i]));
        return sequence.value
            .slice(at + 1)
            .flatMap((id) => byId.get(id) ?? [])
            .slice(0, 6);
    });
    const position = computed(() => ({
        at: sequence.value.indexOf(itemId.value) + 1,
        of: sequence.value.length,
    }));

    const goTo = (id: number) => {
        if (id && id !== itemId.value) patchQuery({ item: String(id) });
    };
    const step = (by: 1 | -1): boolean => {
        const id = by > 0 ? nextId.value : previousId.value;
        goTo(id);
        return id !== 0;
    };

    function close() {
        const back = String(window.history.state?.back ?? '');
        // The entry before is this page without the viewer: go back to it, no extra entry
        if (back && router.resolve(back).path === route.path && !router.resolve(back).query.item) {
            router.back();
        } else patchQuery({ item: undefined, play: undefined });
    }

    return {
        item,
        isOpen,
        scope,
        autoNext,
        playing,
        nextId,
        previousId,
        upNext,
        position,
        open,
        play,
        playItems,
        goTo,
        step,
        close,
    };
}

export type TierViewer = ReturnType<typeof useTierViewer>;

const TIER_VIEWER_KEY: InjectionKey<TierViewer> = Symbol('tier-viewer');

export const provideTierViewer = (viewer: TierViewer) => provide(TIER_VIEWER_KEY, viewer);

export function useTierViewerContext(): TierViewer {
    const viewer = inject(TIER_VIEWER_KEY);
    if (!viewer) throw new Error('No tier viewer provided');
    return viewer;
}
