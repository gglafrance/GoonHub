import type { Slot } from '~/utils/slotQueue';

// Shared by every map thumbnail of the tab
const queue = createSlotQueue(6);

/**
 * Lets an image load when its turn comes (docs/LIBRARY_MAP.md): `granted` becomes true once it
 * is wanted and one of the few slots of the tab is free. Call `release` when it is loaded or
 * failed; leaving the page releases it too.
 */
export const useImageSlot = (wanted: () => boolean) => {
    const granted = ref(false);
    let slot: Slot | null = null;

    watch(
        wanted,
        (want) => {
            if (want && !slot) slot = queue.acquire(() => (granted.value = true));
        },
        { immediate: true },
    );

    const release = () => slot?.release();
    onBeforeUnmount(release);

    return { granted, release };
};
