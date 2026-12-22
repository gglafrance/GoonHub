import type { MosaicAudio } from '~/utils/mosaic';
import type { TierCardSize } from '~/utils/tierViewer';

const KEY = 'goonhub:tier-lists';

interface TierListPrefs {
    size: TierCardSize;
    /** The viewer goes on to the next item by itself */
    autoNext: boolean;
    /** Sound of the viewer; null: the default volume of the account */
    audio: MosaicAudio | null;
}

const prefs = reactive<TierListPrefs>({ size: 'md', autoNext: false, audio: null });
let loaded = false;

function load() {
    if (loaded || !import.meta.client) return;
    loaded = true;
    try {
        const raw = JSON.parse(localStorage.getItem(KEY) ?? '{}') as Partial<TierListPrefs>;
        if (TIER_CARD_SIZES.some((s) => s.value === raw.size)) prefs.size = raw.size!;
        prefs.autoNext = raw.autoNext === true;
        const volume = raw.audio?.volume;
        if (typeof volume === 'number' && volume >= 0 && volume <= 1) {
            prefs.audio = { volume, muted: raw.audio!.muted === true };
        }
    } catch {
        // unreadable: the defaults
    }
    // Outlives the component that asked first
    effectScope(true).run(() => {
        watch(prefs, (p) => localStorage.setItem(KEY, JSON.stringify(p)));
    });
}

/** What this browser remembers of the tier lists: card size, sound and auto-next of the viewer. */
export function useTierListPrefs() {
    load();
    return prefs;
}
