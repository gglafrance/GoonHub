import type { WritableComputedRef } from 'vue';
import type { UserSettings } from '~/types/settings';

/** A setting of the account, edited in the settings draft (saved with the save bar). */
export function useDraftSetting<K extends keyof UserSettings>(
    key: K,
    fallback: NonNullable<UserSettings[K]>,
): WritableComputedRef<NonNullable<UserSettings[K]>> {
    const store = useSettingsStore();
    return computed({
        get: () => (store.draft?.[key] ?? fallback) as NonNullable<UserSettings[K]>,
        set: (value) => {
            if (store.draft) store.draft[key] = value;
        },
    });
}
