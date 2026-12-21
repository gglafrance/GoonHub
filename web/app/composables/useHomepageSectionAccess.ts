import { SECTION_TYPE_META } from '~/types/homepage';
import type { SectionType } from '~/types/homepage';

/**
 * Whether the user may have a homepage section of a type: its permission, and for the TV widget
 * a TV that is turned on (docs/TV_CHANNELS.md).
 */
export const useHomepageSectionAccess = () => {
    const perms = useMyPermissions();
    const tv = useTvStore();
    return (type: SectionType): boolean => {
        const permission = SECTION_TYPE_META[type]?.permission;
        if (permission && !perms.has(permission)) return false;
        return type !== 'on_tv_now' || tv.enabled;
    };
};
