import type { SwipeCard, SwipeVote, SwipeVoteResult } from '~/types/swipe';

interface SwipeDeckOptions {
    /** The session itself changed (over, removed from it): reload it. */
    onSessionChanged: () => void;
    /** A match told by the answer to a vote. */
    onMatch: (card: SwipeCard, matches: number) => void;
}

/**
 * The cards of a session for the signed-in user (docs/SWIPE_MATCH.md). A vote takes the card
 * away at once and is sent in the background (utils/swipeOutbox.ts); the next cards are asked
 * before the last ones are reached. Undo waits for the votes on their way, then brings the last
 * card back.
 */
export function useSwipeDeck(sessionId: string, options: SwipeDeckOptions) {
    const api = useApiSwipe();

    const cards = ref<SwipeCard[]>([]);
    const voted = ref(0);
    const total = ref(0);
    const loading = ref(true);
    const exhausted = ref(false);
    const stalled = ref(false);
    const undoing = ref(false);
    const error = ref('');
    const last = ref<{ sceneId: number; undoable: boolean } | null>(null);
    // The card brought back by the last undo, for its animation
    const returned = ref<number | null>(null);

    // Voted here: a page asked before the server had the vote may still give them
    const votedIds = new Set<number>();
    let loadSeq = 0;
    let voteCount = 0;

    const outbox = createSwipeOutbox({
        send: (e) => api.vote(sessionId, e.sceneId, e.vote),
        onSent,
        onRefused,
        onStalled: (v) => (stalled.value = v),
    });

    function onSent(entry: { sceneId: number }, res: SwipeVoteResult, waiting: number) {
        voted.value = res.voted + waiting;
        total.value = res.total;
        if (!res.match) return;
        markMatched(entry.sceneId);
        options.onMatch(res.match, res.matches);
    }

    function onRefused(entry: { sceneId: number }, e: unknown): boolean {
        const code = swipeErrorCode(e);
        if (code === 'SWIPE_SCENE_GONE' || code === 'SWIPE_CARD_NOT_FOUND') {
            // Deleted while the card was on screen: it does not count, go on
            voted.value = Math.max(0, voted.value - 1);
            return false;
        }
        if (code === 'SWIPE_ALREADY_VOTED') {
            // Voted from another device: that vote stays
            void reload();
            return false;
        }
        if (['SWIPE_OVER', 'SWIPE_NOT_JOINED', 'SWIPE_SESSION_NOT_FOUND'].includes(code)) {
            options.onSessionChanged();
            return true;
        }
        error.value = e instanceof Error ? e.message : 'Your vote could not be saved';
        votedIds.delete(entry.sceneId);
        void reload();
        return false;
    }

    /** A match is final: its vote cannot be undone. */
    function markMatched(sceneId: number) {
        if (last.value?.sceneId === sceneId) last.value = { sceneId, undoable: false };
    }

    async function load(replace = false) {
        const mine = ++loadSeq;
        const votesBefore = voteCount;
        loading.value = true;
        // The answer starts with the cards already here and those whose vote is on its way
        const limit = Math.min(50, SWIPE_DECK_PAGE + cards.value.length + outbox.size);
        try {
            const deck = await api.fetchDeck(sessionId, limit);
            if (mine !== loadSeq) return;
            cards.value = mergeSwipeCards(replace ? [] : cards.value, deck.cards, votedIds);
            voted.value = deck.voted + outbox.size;
            total.value = deck.total;
            exhausted.value = deck.remaining <= limit;
            // Asked before a vote made since: its last vote is already an old one
            if (outbox.size === 0 && voteCount === votesBefore)
                last.value = deck.last_vote && {
                    sceneId: deck.last_vote.scene_id,
                    undoable: deck.last_vote.undoable,
                };
            error.value = '';
        } catch (e: unknown) {
            if (mine === loadSeq)
                error.value = e instanceof Error ? e.message : 'Failed to load the cards';
        } finally {
            if (mine === loadSeq) loading.value = false;
        }
    }

    /** Starts again from what the server has (reconnection, more cards, another device). */
    async function reload() {
        await outbox.idle();
        votedIds.clear();
        await load(true);
    }

    function vote(value: SwipeVote) {
        const card = cards.value[0];
        if (!card || undoing.value) return;
        cards.value = cards.value.slice(1);
        votedIds.add(card.id);
        voteCount++;
        voted.value++;
        returned.value = null;
        last.value = { sceneId: card.id, undoable: true };
        outbox.push({ sceneId: card.id, vote: value });
        if (cards.value.length < SWIPE_DECK_REFILL && !exhausted.value && !loading.value)
            void load();
    }

    async function undo() {
        if (!last.value?.undoable || undoing.value) return;
        undoing.value = true;
        error.value = '';
        try {
            await outbox.idle();
            // The vote that was on its way may have made a match, or been refused
            const target = last.value as { sceneId: number; undoable: boolean } | null;
            if (!target?.undoable) return;
            const res = await api.undo(sessionId, target.sceneId);
            votedIds.delete(target.sceneId);
            voted.value = res.voted;
            total.value = res.total;
            last.value = null;
            if (res.card) {
                const back = res.card;
                returned.value = back.id;
                cards.value = [back, ...cards.value.filter((c) => c.id !== back.id)];
            }
            // Which vote is the last one now
            await load();
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'Failed to undo';
            await load();
        } finally {
            undoing.value = false;
        }
    }

    return {
        cards,
        voted,
        total,
        loading,
        exhausted,
        stalled,
        undoing,
        error,
        returned,
        canUndo: computed(() => !!last.value?.undoable && !undoing.value),
        load,
        reload,
        markMatched,
        vote,
        undo,
    };
}
