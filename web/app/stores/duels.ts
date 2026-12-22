import type { DuelsConfig } from '~/types/duels';

/**
 * Whether the duels and the tier lists are on, and their limits (GET /duels/config). Loaded by
 * the header (HeaderLiveSources): the nav entries and the ranks of the pages are hidden while
 * the feature is off (docs/DUELS.md, docs/TIER_LISTS.md).
 */
export const useDuelsStore = defineStore('duels', () => {
    const config = ref<DuelsConfig | null>(null);
    const perms = useMyPermissions();

    const canDuel = computed(
        () =>
            config.value?.duels_enabled === true &&
            perms.has('duels:use') &&
            perms.has('scenes:view'),
    );
    const canViewTierLists = computed(
        () =>
            config.value?.tier_lists_enabled === true &&
            perms.has('tier_lists:view') &&
            perms.has('scenes:view'),
    );
    const canCreateTierLists = computed(
        () => canViewTierLists.value && perms.has('tier_lists:create'),
    );

    let pending: Promise<void> | null = null;

    async function refresh() {
        try {
            config.value = await useApiDuels().fetchConfig();
        } catch {
            // offline: keep the last known state
        }
    }

    /** Loads the configuration once. */
    function ensureLoaded(): Promise<void> {
        if (config.value) return Promise.resolve();
        if (!pending) pending = refresh().finally(() => (pending = null));
        return pending;
    }

    return {
        config,
        canDuel,
        canViewTierLists,
        canCreateTierLists,
        refresh,
        ensureLoaded,
    };
});
