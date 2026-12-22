import type { PmvConfig } from '~/types/pmv';

/**
 * Configuration of the PMV generator (docs/PMV.md): whether the instance turned it on (else
 * its entries are hidden), its limits, and what the user already uses.
 */
export const usePmvStore = defineStore('pmv', () => {
    const perms = useMyPermissions();
    const config = ref<PmvConfig | null>(null);

    const canUse = computed(() => perms.has('pmv:use') && perms.has('scenes:view'));
    // Shown until the server says it is off
    const enabled = computed(() => config.value?.enabled ?? true);
    const available = computed(() => canUse.value && enabled.value);

    let pending: Promise<void> | null = null;
    const load = async () => {
        try {
            config.value = await useApiPmv().fetchConfig();
        } catch {
            // The pages show their own errors; the limits of the player have defaults
        }
    };

    /** Reads the configuration again (one request at a time). */
    async function refresh() {
        if (!canUse.value) return;
        pending ??= load().finally(() => (pending = null));
        await pending;
    }

    return { config, canUse, enabled, available, refresh };
});
