import type { PermissionName } from '~/types/permissions';

// Page that needs a permission the user lacks: back to the homepage
const deniedRedirect = (
    required: PermissionName[] | undefined,
    permissions: ReturnType<typeof useMyPermissions>,
) => {
    if (!required || required.length === 0 || permissions.hasAny(...required)) return undefined;
    return navigateTo('/');
};

export default defineNuxtRouteMiddleware(async (to, from) => {
    const authStore = useAuthStore();
    // Permissions gate the page blocks synchronously: loaded before the page renders (once per
    // user, a no-op afterwards), refreshed after login and in the background (they are live)
    const permissions = useMyPermissions();

    const isPublicRoute = ['/login'].includes(to.path);

    if (!isPublicRoute) {
        // Determine if this is initial load (from server or direct URL access)
        // vs in-app navigation (clicking links within the app)
        // Note: !from.name means no previous route (initial page load)
        // Query-only changes (same path) are NOT initial loads
        const isInitialLoad = !from.name;

        // Case 1: No user in store at all - redirect to login
        if (!authStore.user) {
            return navigateTo({
                path: '/login',
                query: { redirect: to.fullPath },
            });
        }

        // Case 2: Initial load (direct URL or refresh) - always validate (blocking)
        if (isInitialLoad) {
            // The settings and the permissions are requested together with the session check (one
            // round trip instead of two before the page starts). Their answers are only read once
            // the session is known valid: signed out, they are dropped unread, so a 401 or another
            // error gives exactly the same outcome as when they were requested afterwards.
            // Usually the page's inline script already sent the three (utils/bootRequests.ts).
            const boot = takeBootRequests();
            const settingsSent = boot?.settings ?? useApiSettings().requestSettings();
            const permissionsSent = boot?.permissions ?? permissions.request();
            // a network error surfaces when the answer is read (below), not as an unhandled rejection
            settingsSent.catch(() => {});
            permissionsSent.catch(() => {});
            try {
                const user = await authStore.validateSession(true, boot?.me);
                if (!user) {
                    authStore.$patch({ user: null });
                    return navigateTo({
                        path: '/login',
                        query: { redirect: to.fullPath },
                    });
                }
                // Always fetch fresh settings on initial load (sessionStorage may be stale from another tab)
                const settingsStore = useSettingsStore();
                await Promise.all([
                    settingsStore.loadSettings(settingsSent),
                    permissions.load(true, permissionsSent),
                ]);
            } catch {
                authStore.$patch({ user: null });
                return navigateTo({
                    path: '/login',
                    query: { redirect: to.fullPath },
                });
            }
            return deniedRedirect(to.meta.permissions, permissions);
        }

        // Coming from the login page: another user may have signed in
        const permissionsLoad = permissions.load(from.path === '/login');

        // Case 3: In-app navigation with fresh validation - navigate immediately
        if (authStore.isValidationFresh) {
            // Trust cached user, ensure settings loaded
            const settingsStore = useSettingsStore();
            if (!settingsStore.settings) {
                await settingsStore.loadSettings();
            }
            await permissionsLoad;
            return deniedRedirect(to.meta.permissions, permissions);
        }

        // Case 4: In-app navigation with stale validation - navigate immediately, validate in background
        // Trust cached user for instant navigation
        const settingsStore = useSettingsStore();
        if (!settingsStore.settings) {
            await settingsStore.loadSettings();
        }
        await permissionsLoad;

        // Validate in background (non-blocking), then refresh the permissions (they are live)
        authStore.validateSession().then((isValid) => {
            if (isValid) {
                void permissions.load(true);
            } else {
                // Session invalid, redirect to login
                navigateTo({
                    path: '/login',
                    query: { redirect: to.fullPath },
                });
            }
        });
        return deniedRedirect(to.meta.permissions, permissions);
    }

    // If already logged in and trying to access login page, redirect to home
    if (authStore.user && to.path === '/login') {
        const redirect = to.query.redirect as string;
        return navigateTo(redirect || '/');
    }
});
