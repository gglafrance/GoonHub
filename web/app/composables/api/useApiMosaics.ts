import type {
    MosaicAddTilesResult,
    MosaicCreateBody,
    MosaicTileInput,
    MosaicUpdateBody,
    SavedMosaic,
    SavedMosaicList,
} from '~/types/mosaic';

/**
 * Saved mosaics of the signed-in user (docs/MOSAIC.md, mosaic:use + mosaic:save).
 */
export const useApiMosaics = () => {
    const { fetchOptions, getAuthHeaders, handleResponse, handleResponseWithNoContent } =
        useApiCore();

    const base = '/api/v1/mosaics';
    const url = (uuid: string, rest = '') => `${base}/${encodeURIComponent(uuid)}${rest}`;

    const send = async (method: string, path: string, body?: unknown) =>
        fetch(path, {
            method,
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...(body === undefined ? {} : { body: JSON.stringify(body) }),
        });

    const fetchMosaics = async (): Promise<SavedMosaicList> =>
        handleResponse(await send('GET', base));

    const fetchMosaic = async (uuid: string): Promise<SavedMosaic> =>
        handleResponse(await send('GET', url(uuid)));

    const createMosaic = async (body: MosaicCreateBody): Promise<SavedMosaic> =>
        handleResponse(await send('POST', base, body));

    /** Saves the fields given; 409 (MOSAIC_VERSION_CONFLICT) when changed since the version. */
    const updateMosaic = async (uuid: string, body: MosaicUpdateBody): Promise<SavedMosaic> =>
        handleResponse(await send('PUT', url(uuid), body));

    const addMosaicTiles = async (
        uuid: string,
        tiles: MosaicTileInput[],
    ): Promise<MosaicAddTilesResult> =>
        handleResponse(await send('POST', url(uuid, '/tiles'), { tiles }));

    const removeMosaicTiles = async (uuid: string, keys: string[]): Promise<SavedMosaic> =>
        handleResponse(await send('POST', url(uuid, '/tiles/remove'), { keys }));

    const duplicateMosaic = async (uuid: string, name = ''): Promise<SavedMosaic> =>
        handleResponse(await send('POST', url(uuid, '/duplicate'), { name }));

    const markMosaicOpened = async (uuid: string): Promise<void> =>
        handleResponseWithNoContent(await send('POST', url(uuid, '/opened')));

    const deleteMosaic = async (uuid: string): Promise<void> =>
        handleResponseWithNoContent(await send('DELETE', url(uuid)));

    return {
        fetchMosaics,
        fetchMosaic,
        createMosaic,
        updateMosaic,
        addMosaicTiles,
        removeMosaicTiles,
        duplicateMosaic,
        markMosaicOpened,
        deleteMosaic,
    };
};
