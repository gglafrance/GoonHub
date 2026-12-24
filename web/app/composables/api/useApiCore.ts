/**
 * For the requests of the header (badges, state of the features): the browser sends them after the
 * ones of the page when both wait for a connection (6 per host in HTTP/1.1).
 */
export const LOW_PRIORITY: RequestInit = { priority: 'low' };

/**
 * Core API utilities shared across all domain-specific API composables.
 * Provides fetch wrapper with authentication and error handling.
 */
export const useApiCore = () => {
    const authStore = useAuthStore();

    // Common fetch options that include credentials for cookie-based auth
    const fetchOptions = (): RequestInit => ({
        credentials: 'include', // Send HTTP-only cookies
    });

    const getAuthHeaders = () => {
        const headers: Record<string, string> = {
            'Content-Type': 'application/json',
        };
        // No longer need to manually add Authorization header
        // as authentication is handled via HTTP-only cookies
        return headers;
    };

    const handleResponse = async (response: Response) => {
        if (response.status === 401) {
            // Reset validation timestamp to force revalidation on next check
            authStore.invalidateValidation();
            authStore.logout();
            throw new Error('Unauthorized');
        }

        if (!response.ok) {
            let error: { error?: string } | null = null;
            try {
                error = (await readResponseBody(response)) as { error?: string } | null;
            } catch {
                // not JSON: the status says enough
            }
            // status and body let callers handle specific answers (e.g. 409 with the existing entity)
            throw Object.assign(
                new Error(error?.error || `Request failed with status ${response.status}`),
                {
                    status: response.status,
                    body: error,
                },
            );
        }

        // 204 No Content (DELETE endpoints) and empty bodies give null
        return readResponseBody(response);
    };

    /** Request with the auth cookies: the decoded JSON (null without content), throws on errors. */
    const request = async <T>(url: string, init: RequestInit = {}): Promise<T> => {
        const response = await fetch(url, {
            headers: getAuthHeaders(),
            ...fetchOptions(),
            ...init,
        });
        return handleResponse(response);
    };

    /** `request` with a method and a JSON body (none when undefined). */
    const send = <T>(
        method: string,
        url: string,
        body?: unknown,
        init: RequestInit = {},
    ): Promise<T> =>
        request<T>(url, {
            ...init,
            method,
            body: body === undefined ? undefined : JSON.stringify(body),
        });

    // Handle responses that may return 204 No Content
    const handleResponseWithNoContent = async (response: Response) => {
        if (response.status === 401) {
            // Reset validation timestamp to force revalidation on next check
            authStore.invalidateValidation();
            authStore.logout();
            throw new Error('Unauthorized');
        }
        if (!response.ok && response.status !== 204) {
            const error = await response.json();
            throw new Error(error.error || 'Request failed');
        }
    };

    return {
        fetchOptions,
        getAuthHeaders,
        handleResponse,
        handleResponseWithNoContent,
        request,
        send,
    };
};
