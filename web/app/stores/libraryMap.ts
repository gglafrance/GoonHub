import type { LibraryMapStatus } from '~/types/libraryMap';

/**
 * Library map state shared by the header, the map, the homepage widget and the watch page
 * (docs/LIBRARY_MAP.md): whether the instance has the map on, its limits, and `version`, which
 * increases when the user watched something (library_map:changed, any tab or device). Started by
 * the header (HeaderLiveSources) for users with library_map:use.
 */
export const useLibraryMapStore = defineStore('libraryMap', () => {
    const status = ref<LibraryMapStatus | null>(null);
    const version = ref(0);

    const perms = useMyPermissions();
    const allowed = computed(() => perms.has('library_map:use') && perms.has('scenes:view'));
    const enabled = computed(() => status.value?.enabled === true);
    const canUse = computed(() => allowed.value && enabled.value);
    const canExpedition = computed(() => canUse.value && perms.has('library_map:expedition'));
    const canCompare = computed(() => canUse.value && perms.has('library_map:compare'));

    let unsubscribe: (() => void) | null = null;

    async function refresh() {
        if (!allowed.value) return;
        try {
            status.value = await useApiLibraryMap().fetchStatus();
        } catch {
            // offline: keep the last known state
        }
    }

    /** Loads the state and follows its changes (idempotent). */
    function start() {
        if (unsubscribe || !import.meta.client) return;
        unsubscribe = onSSEEvent(LIBRARY_MAP_SSE_EVENT, () => version.value++);
        refresh();
    }

    function stop() {
        unsubscribe?.();
        unsubscribe = null;
        status.value = null;
    }

    return {
        status,
        version,
        allowed,
        enabled,
        canUse,
        canExpedition,
        canCompare,
        refresh,
        start,
        stop,
    };
});
