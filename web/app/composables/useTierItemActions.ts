import type { TierListItem } from '~/types/tierLists';

/**
 * Stars and like of the user on an item of a tier list, whatever its type: on its scene for a
 * marker. Shown at once in the list, put back when refused.
 */
export function useTierItemActions() {
    const { patchItems, error } = useTierListEditorContext();
    const scenes = useApiScenes();
    const actors = useApiActors();
    const studios = useApiStudios();

    /** The items that show the same thing (the markers of a scene). */
    const same = (item: TierListItem) => (i: TierListItem) =>
        item.type === 'marker' ? i.scene_id === item.scene_id : i.id === item.id;

    async function run(
        item: TierListItem,
        fields: Partial<TierListItem>,
        send: () => Promise<unknown>,
    ) {
        patchItems(same(item), fields);
        try {
            return await send();
        } catch (e) {
            patchItems(same(item), { stars: item.stars, liked: item.liked });
            error.value = e instanceof Error ? e.message : 'Failed to save';
            return null;
        }
    }

    /** Sets the stars, 0 to take them back. */
    const rate = (item: TierListItem, stars: number) =>
        run(item, { stars }, () => {
            if (item.type === 'actor') {
                return stars
                    ? actors.setActorRating(item.uuid!, stars)
                    : actors.deleteActorRating(item.uuid!);
            }
            if (item.type === 'studio') {
                return stars
                    ? studios.setStudioRating(item.uuid!, stars)
                    : studios.deleteStudioRating(item.uuid!);
            }
            return stars
                ? scenes.setSceneRating(item.scene_id!, stars)
                : scenes.deleteSceneRating(item.scene_id!);
        });

    const toggleLike = async (item: TierListItem) => {
        const res = (await run(item, { liked: !item.liked }, () => {
            if (item.type === 'actor') return actors.toggleActorLike(item.uuid!);
            if (item.type === 'studio') return studios.toggleStudioLike(item.uuid!);
            return scenes.toggleSceneLike(item.scene_id!);
        })) as { liked?: boolean } | null;
        if (typeof res?.liked === 'boolean') patchItems(same(item), { liked: res.liked });
    };

    return { rate, toggleLike };
}
