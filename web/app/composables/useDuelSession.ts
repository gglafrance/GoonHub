import type {
    DuelAnswer,
    DuelPair,
    DuelResult,
    DuelSession,
    RankedItem,
    RankedType,
} from '~/types/duels';

/** What the last answers did, newest first (shown under the pair, undone from the top). */
export interface DuelHistoryEntry {
    pair: DuelPair;
    result: DuelResult;
    answer: DuelAnswer;
}

type Pick2 = [number, number];

const pairKey = (p: DuelPair): Pick2 => [p.left.id, p.right.id];

const statusOf = (e: unknown) => (e as { status?: number } | null)?.status ?? 0;
const codeOf = (e: unknown) => (e as { body?: { code?: string } } | null)?.body?.code ?? '';
const textOf = (e: unknown, fallback: string) =>
    e instanceof Error && e.message ? e.message : fallback;

/**
 * A duel session being played (pages/duels/[uuid].vue, docs/DUELS.md): the pair shown, the next
 * ones kept ready, the answers and the undo.
 *
 * An endless session keeps DUEL_QUEUE_SIZE pairs: the answer shows the next one at once and is
 * sent in the background, one request at a time so that the server gets them in the order they
 * were made. A tournament waits for the answer: the next match may depend on it. A lost answer is
 * sent again with the same client id, which counts once; when it is refused, the pair comes back.
 */
export const useDuelSession = (uuid: string) => {
    const api = useApiDuels();

    const session = ref<DuelSession | null>(null);
    const queue = ref<DuelPair[]>([]);
    const history = ref<DuelHistoryEntry[]>([]);
    const loading = ref(true);
    const missing = ref(false);
    const error = ref('');
    /** Every pair was compared: "keep going" allows repeats */
    const exhausted = ref(false);
    const allowRepeats = ref(false);
    /** A step that must be waited for (match, undo) */
    const busy = ref(false);
    /** Answers not recorded yet */
    const pending = ref(0);

    const pair = computed(() => queue.value[0] ?? null);
    const bracket = computed(() => session.value?.bracket ?? null);
    const isBracket = computed(() => session.value?.mode === 'bracket');
    const finished = computed(() => isBracket.value && !!session.value?.finished_at);
    const canUndo = computed(
        () => !busy.value && (pending.value > 0 || (session.value?.duels ?? 0) > 0),
    );

    // Pairs being answered: the server does not know them yet
    const answering: Pick2[] = [];
    let chain: Promise<unknown> = Promise.resolve();
    let refilling: Promise<void> | null = null;
    // An undo or a refused answer makes the pairs asked before it out of date
    let generation = 0;
    let disposed = false;

    /** Runs the requests that change the session one after the other. */
    const enqueue = <T>(step: () => Promise<T>): Promise<T> => {
        const run = chain.then(step, step);
        chain = run.catch(() => {});
        return run;
    };

    const fail = (e: unknown, fallback: string) => {
        if (statusOf(e) === 404 && codeOf(e) !== 'DUEL_ITEM_GONE') missing.value = true;
        else error.value = textOf(e, fallback);
    };

    async function fetchPairs() {
        const mine = generation;
        const wanted = (isBracket.value ? 1 : DUEL_QUEUE_SIZE) - queue.value.length;
        if (wanted <= 0) return;
        const exclude = [...queue.value.map(pairKey), ...answering];
        const next = await api.nextPairs(uuid, wanted, exclude, allowRepeats.value);
        if (disposed || mine !== generation) return;
        session.value = next.session;
        const known = new Set(queue.value.map((p) => pairKey(p).join(':')));
        queue.value = [
            ...queue.value,
            ...next.pairs.filter((p) => !known.has(pairKey(p).join(':'))),
        ];
        exhausted.value = next.exhausted && queue.value.length === 0;
    }

    /** Fills the queue (one request at a time). */
    function refill(): Promise<void> {
        if (!refilling) {
            const mine = generation;
            refilling = fetchPairs()
                .catch((e: unknown) => {
                    if (mine === generation && queue.value.length === 0) {
                        fail(e, 'Failed to load the next pair');
                    }
                })
                .finally(() => {
                    refilling = null;
                    if (mine !== generation && !disposed) void refill();
                });
        }
        return refilling;
    }

    async function load() {
        loading.value = true;
        error.value = '';
        await refill();
        loading.value = false;
    }

    /** Sends an answer, again once when the request was lost. */
    async function record(p: DuelPair, result: DuelResult): Promise<DuelAnswer> {
        const clientId = newClientId();
        try {
            return await api.answerDuel(uuid, clientId, p.left.id, p.right.id, result);
        } catch (e) {
            if (statusOf(e) !== 0 && statusOf(e) < 500) throw e;
            await new Promise((resolve) => setTimeout(resolve, 800));
            return api.answerDuel(uuid, clientId, p.left.id, p.right.id, result);
        }
    }

    function recorded(p: DuelPair, result: DuelResult, answer: DuelAnswer) {
        history.value = [{ pair: p, result, answer }, ...history.value].slice(0, 20);
        const s = session.value;
        if (!s) return;
        session.value = {
            ...s,
            duels: s.duels + 1,
            finished_at: answer.finished_at,
            bracket: s.bracket
                ? { ...s.bracket, winners: answer.winners ?? s.bracket.winners }
                : null,
        };
    }

    async function answerMatch(p: DuelPair, result: DuelResult) {
        busy.value = true;
        try {
            const answer = await enqueue(() => record(p, result));
            recorded(p, result, answer);
            generation++;
            queue.value = [];
        } catch (e) {
            // Decided in another tab, or an entrant went away: read the bracket again
            if (statusOf(e) !== 409 && statusOf(e) !== 404) {
                fail(e, 'Failed to save the answer');
                return;
            }
            generation++;
            queue.value = [];
        } finally {
            busy.value = false;
        }
        await refill();
    }

    function answer(result: DuelResult) {
        const p = pair.value;
        if (!p || busy.value || !session.value) return;
        if (!duelAnswerAllowed(session.value.mode, result)) return;
        error.value = '';
        if (isBracket.value) {
            void answerMatch(p, result);
            return;
        }
        queue.value = queue.value.slice(1);
        // A hidden item leaves the pairs already asked
        const gone = result === 'hide_left' ? p.left.id : result === 'hide_right' ? p.right.id : 0;
        if (gone) queue.value = queue.value.filter((q) => !pairKey(q).includes(gone));
        const key = pairKey(p);
        answering.push(key);
        pending.value++;
        void enqueue(() => record(p, result))
            .then((a) => recorded(p, result, a))
            .catch((e: unknown) => {
                if (disposed) return;
                if (codeOf(e) !== 'DUEL_ITEM_GONE') queue.value = [p, ...queue.value];
                fail(e, 'Failed to save the answer');
            })
            .finally(() => {
                const at = answering.indexOf(key);
                if (at >= 0) answering.splice(at, 1);
                pending.value--;
                if (!disposed) void refill();
            });
        void refill();
    }

    /** Takes back the last answer and shows its pair again. */
    async function undo() {
        if (!canUndo.value) return;
        busy.value = true;
        error.value = '';
        try {
            const res = await enqueue(() =>
                api.undoDuel(uuid, history.value[0]?.answer.duel_id ?? 0),
            );
            generation++;
            session.value = res.session;
            history.value = history.value.slice(1);
            exhausted.value = false;
            const rest = isBracket.value ? [] : queue.value;
            queue.value = res.pair ? [res.pair, ...rest] : rest;
        } catch (e) {
            // Something was answered or undone in another tab: what is shown here is out of date
            if (statusOf(e) === 409) history.value = [];
            fail(e, 'Failed to undo');
        } finally {
            busy.value = false;
        }
        void refill();
    }

    /** Goes on with pairs already compared. */
    async function keepGoing() {
        allowRepeats.value = true;
        exhausted.value = false;
        await refill();
    }

    /** The matches after this one whose two sides are known, to preload them. */
    const upcoming = computed<{ left: RankedItem; right: RankedItem }[]>(() => {
        if (!isBracket.value) return queue.value.slice(1);
        const b = bracket.value;
        if (!b) return [];
        const items = new Map(b.items.map((i) => [i.id, i]));
        const now = pair.value?.match ?? -1;
        const out: { left: RankedItem; right: RankedItem }[] = [];
        for (let m = now + 1; m < b.winners.length && out.length < 1; m++) {
            const [l, r] = bracketSides(b, m);
            const left = items.get(l);
            const right = items.get(r);
            if (left && right) out.push({ left, right });
        }
        return out;
    });

    const itemType = computed<RankedType>(() => session.value?.item_type ?? 'scene');

    onScopeDispose(() => {
        disposed = true;
    });

    return {
        session,
        itemType,
        pair,
        upcoming,
        history,
        loading,
        missing,
        error,
        exhausted,
        busy,
        pending,
        bracket,
        isBracket,
        finished,
        canUndo,
        load,
        answer,
        undo,
        keepGoing,
    };
};
