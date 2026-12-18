import type { AppearanceDefault, AppearanceView } from '~/types/settings';

/**
 * Appearance API (docs/THEMES.md). The user's own theme and accent are saved with the other
 * settings (PATCH /settings, fields theme and accent_color).
 */
export const useApiAppearance = () => {
    const { fetchOptions, getAuthHeaders, handleResponse } = useApiCore();

    /** Instance default theme and accent: public (the login page uses it). */
    const getInstanceAppearance = async (): Promise<AppearanceDefault> => {
        const response = await fetch('/api/v1/appearance', { ...fetchOptions() });
        if (!response.ok) throw new Error(`Request failed with status ${response.status}`);
        return response.json();
    };

    /** Theme and accent applied to the signed-in user, and the instance default. */
    const getMyAppearance = async (): Promise<AppearanceView> => {
        const response = await fetch('/api/v1/settings/appearance', {
            headers: getAuthHeaders(),
            ...fetchOptions(),
        });
        return handleResponse(response);
    };

    /** Sets the instance default (appearance:manage_default). */
    const setInstanceAppearance = async (
        appearance: AppearanceDefault,
    ): Promise<AppearanceDefault> => {
        const response = await fetch('/api/v1/admin/appearance', {
            method: 'PUT',
            headers: getAuthHeaders(),
            ...fetchOptions(),
            body: JSON.stringify(appearance),
        });
        return handleResponse(response);
    };

    return { getInstanceAppearance, getMyAppearance, setInstanceAppearance };
};
