import type { EntityKind } from '~/types/entity';

/** The requests of the actors or of the studios, under the same names. */
export const useEntityApi = (kind: EntityKind) => {
    if (kind === 'actor') {
        const api = useApiActors();
        return {
            fetchByUUID: api.fetchActorByUUID,
            update: api.updateActor,
            remove: api.deleteActor,
            fetchScenes: api.fetchActorScenes,
            fetchAllSceneIDs: api.fetchAllActorSceneIDs,
            fetchInteractions: api.fetchActorInteractions,
            setRating: api.setActorRating,
            deleteRating: api.deleteActorRating,
            toggleLike: api.toggleActorLike,
        };
    }
    const api = useApiStudios();
    return {
        fetchByUUID: api.fetchStudioByUUID,
        update: api.updateStudio,
        remove: api.deleteStudio,
        fetchScenes: api.fetchStudioScenes,
        fetchAllSceneIDs: api.fetchAllStudioSceneIDs,
        fetchInteractions: api.fetchStudioInteractions,
        setRating: api.setStudioRating,
        deleteRating: api.deleteStudioRating,
        toggleLike: api.toggleStudioLike,
    };
};
