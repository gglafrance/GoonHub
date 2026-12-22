// Search of the settings page and of the command palette: the pages, and the settings inside
// them (docs/SETTINGS.md). The settings live in the templates of the panels, so their labels are
// listed here; web/tests/settingsSearch.test.ts fails when a label no longer exists.
import {
    settingsPageKey,
    settingsPageLink,
    type SettingsLocation,
    type SettingsSection,
} from './settingsTabs';

/** Anchor of a setting (data-setting of SettingsRow and the like) from its label. */
export function settingAnchor(label: string): string {
    return label
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, '-')
        .replace(/^-|-$/g, '');
}

/** Page key (settingsPageKey) -> labels of its settings, "Label|other words" when useful. */
export const SETTINGS_INDEX: Record<string, readonly string[]> = {
    account: ['Username|change name', 'Current password|change', 'New password|change'],
    privacy: [
        'Invisible|hide online presence',
        'Who can send friend requests',
        'Who can message me|messages',
        'Notices for new messages|notifications toast',
    ],
    appearance: ['Theme|dark', 'Accent color'],
    'appearance@instance': ['Theme|default', 'Accent color|default'],
    'app/general': [
        'Videos per page|pagination',
        'Page size menu|pagination selector',
        'Page buttons|pagination position top bottom',
        'Markers page opens on|grouped all',
        'Cycle the thumbnails|markers',
        'Advanced marker filters',
        'Date format',
        'Keyboard|azerty qwerty layout shortcuts',
        "Show what's new after an update|changelog",
    ],
    'app/display': [
        'Card size|density grid',
        'Page width|wide content',
        'Infinite scroll|pagination',
        'Watch progress|cards bar',
        'Names on the library map',
        'Search results|grid table view',
        'Videos of an actor|grid table view',
        'Videos of a studio|grid table view',
        'Videos of a folder|grid table view',
        'Table columns',
        'Playlists open as|view player gallery',
    ],
    'app/sort-defaults': [
        'Videos|sort search',
        'Actors|sort',
        'Videos of an actor|sort',
        'Studios|sort',
        'Videos of a studio|sort',
        'Markers|sort',
        'Tags|sort picker',
    ],
    homepage: ['Open on|tab default', 'Upload area'],
    player: [
        'Autoplay|start',
        'Loop|repeat',
        'Default volume|sound',
        'Mini-player|corner picture in picture',
        'Thumbnail strip|scrubber sprites',
        'How the strip moves|scrubber centered stash',
        'Mouse wheel on the strip|scrubber scroll',
        'Most replayed curve|heatmap',
        'Record what I replay|heatmap history',
        'Ambient glow|blur performance',
        'A/B loop buttons|ab repeat',
        'Loop markers|repeat range',
        'Play the next video|playlist auto-advance',
        'Countdown|playlist',
        'Remove once watched|watch later queue',
        'Play new items|watch later queue position',
        'Gestures|touch swipe phone',
        'Double-tap skips|touch seek',
    ],
    'app/advanced': [
        'Convert videos while they play|transcoding ffmpeg on the fly',
        'Link previews|opengraph discord metadata',
        'Videos per smart playlist|limit maximum',
        'Mosaics per account|limit maximum',
        'Clear the conversion cache|transcode disk',
    ],
    'app/search': [
        'Most results of a search|limit max hits',
        'Rebuild the search index|reindex meilisearch',
    ],
    duplicates: [
        'Compare|fingerprint mode audio visual dual',
        'Timing tolerance',
        'Match density',
        'Shortest sound match|min hashes audio',
        'Sound match spread over|min span audio',
        'Ignore sounds found in more than|max hash frequency',
        'Difference allowed between two frames|hamming visual',
        'Shortest picture match|min frames visual',
        'Picture match spread over|min span visual',
        'Delete the copies not kept|resolved files',
        'Wait before deleting',
    ],
    tracklists: [
        'Tracklists|enable',
        'Analyze new videos',
        'Label of the created markers',
        'Compare the sound|audio',
        'Compare the picture|visual',
        'Shortest excerpt by sound',
        'Shortest excerpt by picture',
        'Sound tolerance',
        'Picture tolerance',
        'Ignore sounds present in more than',
        'Same video from',
        'Fingerprint items per batch|load',
        'ClickHouse threads|load cpu',
        'Pause between two batches|load',
    ],
    'jobs/manual': ['Scan the library|import new videos'],
    'jobs/workers': [
        'Metadata',
        'Thumbnail',
        'Sprites',
        'Previews|animated',
        'Fingerprint',
        'Integrity',
    ],
    'jobs/scheduling': [
        'Time zone|timezone clock',
        'Quiet hours|night',
        'Jobs at once|global limit',
        'New videos first|priority',
        'A video is new for|hours',
    ],
    'jobs/processing': [
        'Small thumbnail size|dimension',
        'Small thumbnail quality|webp',
        'Large thumbnail size|dimension',
        'Large thumbnail quality|webp',
        'Sprite quality|webp seek',
        'Processes per video|ffmpeg concurrency',
        'Marker thumbnails|static animated',
        'Marker clip length',
        'Marker clip compression|crf',
        'Make hover previews|scene preview',
        'Clips per preview',
        'Preview clip length',
        'Preview compression|crf',
    ],
    'tv/general': [
        'TV channels|enable',
        'Planned ahead|horizon',
        'No repeat within',
        'Overrun of a slot',
        'Show what comes next during the pause|bumper',
        'Pause|gap',
        'Shortest video',
        'Longest video',
        'Short videos|blocks',
        'Short means up to',
        'Length of a block',
        'Time zone|timezone',
        'Counts as a view and goes into the history',
        'Shows as the current activity of the user|presence',
        'Show how many people watch each channel|viewers',
        'A programme can be started from the beginning|restart',
        'View counted after',
        'Live chat',
        'Live reactions over the video',
        'Messages kept|chat history',
        'Longest message|chat',
        'Messages per user|chat rate limit',
        'Reactions per user|rate limit',
        'Quick reactions|emoji',
        'Show the TV guide',
        'Hours shown|guide',
        'Users can make personal channels',
        'Channels at most|limit',
        'Personal channels per user|limit',
    ],
    'swipe-match': [
        'Swipe Match|enable',
        'People per session|participants',
        'Largest deck|cards',
        'Default deck|cards',
        'Shortest video|minimum duration',
        'Session lifetime',
        'Running sessions per person|limit',
        'Keep finished sessions|retention',
    ],
    pmv: [
        'PMV generator|enable',
        'Largest music file|size mb',
        'Longest music|minutes',
        'Music storage per account|quota',
        'PMVs per account|limit',
        'Cuts per PMV|limit',
    ],
    duels: [
        'Duels|enable',
        'Items compared at most|pool',
        'Duels before a rank|reliable',
        'Uncertainty allowed for a rank|deviation',
        'Tier lists|enable',
        'Lists per account|limit',
        'Items per list|limit',
    ],
    'library-map': [
        'Library map|enable',
        'Watched after|seconds',
        'Or after a part of the scene|percent',
        'Count imported views|stash',
        'Zones on a map',
        'Scenes of an expedition',
        'Largest expedition',
        'Smallest zone compared|friends',
    ],
    'torrents/integration': [
        'qBittorrent integration|enable',
        'WebUI URL|address',
        'Username',
        'Password',
        'Test connection',
        'Default category',
        'Default storage path',
        'Poll interval|refresh',
    ],
    'torrents/library': [
        'Link automatically on sync',
        'Backfill|link existing',
        'Import completed torrents|auto import',
        'Imported extensions',
        'qBittorrent category as a tag',
        'qBittorrent tags as tags',
        'Tag prefix',
        'Torrent comment as source URL',
        'Torrent name|title',
        'Tracker rules',
        'When a linked scene is deleted from GoonHub|remove torrent',
    ],
    'torrents/seeding': [
        'Seeding rotation|enable',
        'Seeding torrents at most|limit',
        'Run every|interval',
        'Minimum active time',
        'Changes per run at most',
        'Tag of the managed torrents',
        'Read tracker messages every',
        'Keep tracker history|retention',
        'Keep the activity log|retention',
    ],
    'torrents/operations': [
        'Check the torrents every|monitor',
        'Stalled after',
        'Look for orphan files every',
        'Files read by an orphan scan',
        'Directories read at once',
        'Refuse adds that do not fit|disk space',
        'New torrents go to the storage path with the most free space',
        'Reserve|disk space',
        'Stop downloads when space runs low|disk guard',
        'Stop below|disk guard',
        'Start again above|disk guard',
        'Check the free space every',
        'Use the alternative speed limits while videos play|throttle',
        'Download limit|speed',
        'Upload limit|speed',
        'Back to normal after|throttle',
        'Torrent completed|notification toast',
        'Scenes imported from a torrent|notification toast',
        'Torrent in error|notification toast',
        'Disk guard stopped or started downloads|notification toast',
    ],
    'torrents/previews': [
        'Peek size',
        'End of MP4 files',
        'Frames per peek',
        'Peeks at the same time',
        'Peek timeout',
        'Image cache',
        'Image extensions',
    ],
};

export interface SettingsMatch extends SettingsLocation {
    /** Label of the setting; '' for the page itself. */
    setting: string;
    to: string;
    score: number;
}

const normalize = (s: string) =>
    s
        .toLowerCase()
        .normalize('NFD')
        .replace(/[\u0300-\u036f]/g, '');

/** 0 when a word is missing; the start of the label counts most, other words least. */
function score(words: readonly string[], label: string, context: string): number {
    const name = normalize(label);
    const rest = normalize(context);
    let total = 0;
    for (const word of words) {
        if (name.startsWith(word)) total += 8;
        else if (name.split(/[^a-z0-9]+/).some((w) => w.startsWith(word))) total += 6;
        else if (name.includes(word)) total += 3;
        else if (rest.includes(word)) total += 1;
        else return 0;
    }
    return total / words.length;
}

/** Every page and setting the user can open. */
export function settingsEntries(sections: readonly SettingsSection[]) {
    return sections.flatMap((section) =>
        section.pages.flatMap((page) => {
            const to = settingsPageLink(page);
            const context = `${section.label} ${page.label} ${page.keywords ?? ''}`;
            return [
                { section, page, setting: '', to, label: page.label, context },
                ...(SETTINGS_INDEX[settingsPageKey(page)] ?? []).map((entry) => {
                    const [label = '', words = ''] = entry.split('|');
                    return {
                        section,
                        page,
                        setting: label,
                        to: `${to}&setting=${settingAnchor(label)}`,
                        label,
                        context: `${context} ${words}`,
                    };
                }),
            ];
        }),
    );
}

export function searchSettings(
    sections: readonly SettingsSection[],
    query: string,
    limit = 30,
): SettingsMatch[] {
    const words = normalize(query).split(/\s+/).filter(Boolean);
    if (!words.length) return [];
    return settingsEntries(sections)
        .map(({ label, context, ...entry }) => ({
            ...entry,
            // At the same score, a page goes before the settings
            score: score(words, label, context) + (entry.setting ? 0 : 0.5),
        }))
        .filter((m) => m.score >= 1)
        .sort((a, b) => b.score - a.score)
        .slice(0, limit);
}
