import type { EntityKind } from '~/types/entity';

/** The user's rating (half stars, optimistic) and like of an actor or a studio. */
export const useEntityInteractions = (
    kind: EntityKind,
    entity: Readonly<Ref<{ uuid: string } | null>>,
) => {
    const api = useEntityApi(kind);

    const currentRating = ref(0);
    const hoverRating = ref(0);
    const isHovering = ref(false);
    const liked = ref(false);
    const likeAnimating = ref(false);

    const displayRating = computed(() =>
        isHovering.value ? hoverRating.value : currentRating.value,
    );

    const load = async () => {
        if (!entity.value) return;
        try {
            const res = await api.fetchInteractions(entity.value.uuid);
            currentRating.value = res.rating || 0;
            liked.value = res.liked || false;
        } catch {
            // Silently fail for interactions
        }
    };

    const starState = (star: number): 'full' | 'half' | 'empty' => {
        if (displayRating.value >= star) return 'full';
        return displayRating.value >= star - 0.5 ? 'half' : 'empty';
    };

    const hoverStar = (star: number, leftHalf: boolean) => {
        isHovering.value = true;
        hoverRating.value = leftHalf ? star - 0.5 : star;
    };

    const leaveStars = () => {
        isHovering.value = false;
        hoverRating.value = 0;
    };

    /** Rates; the current rating again clears it. */
    const clickStar = async (star: number, leftHalf: boolean) => {
        if (!entity.value) return;
        const { uuid } = entity.value;
        const picked = leftHalf ? star - 0.5 : star;
        const previous = currentRating.value;
        const next = picked === previous ? 0 : picked;
        currentRating.value = next;
        try {
            if (next) await api.setRating(uuid, next);
            else await api.deleteRating(uuid);
        } catch {
            currentRating.value = previous;
        }
    };

    const toggleLike = async () => {
        if (!entity.value) return;
        const wasLiked = liked.value;
        liked.value = !wasLiked;
        likeAnimating.value = true;
        setTimeout(() => {
            likeAnimating.value = false;
        }, 300);

        try {
            liked.value = (await api.toggleLike(entity.value.uuid)).liked;
        } catch {
            liked.value = wasLiked;
        }
    };

    return {
        isHovering,
        displayRating,
        liked,
        likeAnimating,
        load,
        starState,
        hoverStar,
        leaveStars,
        clickStar,
        toggleLike,
    };
};
