// Curated qBittorrent preferences shown by Settings > Torrents > qBittorrent (every other key
// is in the raw editor). Field types follow the current JSON value; enums are listed here.
// Tests in web/tests/qbittorrentPreferences.test.ts.

export interface PreferenceOption {
    value: number | string;
    label: string;
}

export interface PreferenceDef {
    key: string;
    label: string;
    hint?: string;
    options?: PreferenceOption[];
}

export interface PreferenceGroup {
    id: string;
    label: string;
    prefs: PreferenceDef[];
}

const BYTES_PER_S = 'bytes/s, 0 = unlimited';

export const QBITTORRENT_PREFERENCE_GROUPS: PreferenceGroup[] = [
    {
        id: 'downloads',
        label: 'Downloads',
        prefs: [
            { key: 'save_path', label: 'Default save path', hint: 'qBittorrent side' },
            { key: 'temp_path_enabled', label: 'Keep incomplete torrents in another folder' },
            { key: 'temp_path', label: 'Incomplete torrents folder' },
            { key: 'preallocate_all', label: 'Pre-allocate disk space for all files' },
            { key: 'incomplete_files_ext', label: 'Append .!qB to incomplete files' },
            {
                key: 'torrent_content_layout',
                label: 'Content layout',
                options: [
                    { value: 'Original', label: 'Original' },
                    { value: 'Subfolder', label: 'Create subfolder' },
                    { value: 'NoSubfolder', label: "Don't create subfolder" },
                ],
            },
            { key: 'add_stopped_enabled', label: 'Add torrents stopped' },
            {
                key: 'torrent_stop_condition',
                label: 'Stop condition',
                options: [
                    { value: 'None', label: 'None' },
                    { value: 'MetadataReceived', label: 'Metadata received' },
                    { value: 'FilesChecked', label: 'Files checked' },
                ],
            },
            { key: 'excluded_file_names_enabled', label: 'Exclude file names' },
            { key: 'excluded_file_names', label: 'Excluded file names' },
        ],
    },
    {
        id: 'connection',
        label: 'Connection',
        prefs: [
            { key: 'listen_port', label: 'Listening port' },
            { key: 'upnp', label: 'UPnP / NAT-PMP port forwarding' },
            {
                key: 'bittorrent_protocol',
                label: 'Peer connection protocol',
                options: [
                    { value: 0, label: 'TCP and uTP' },
                    { value: 1, label: 'TCP' },
                    { value: 2, label: 'uTP' },
                ],
            },
            { key: 'max_connec', label: 'Global maximum connections' },
            { key: 'max_connec_per_torrent', label: 'Maximum connections per torrent' },
            { key: 'max_uploads', label: 'Global maximum upload slots' },
            { key: 'max_uploads_per_torrent', label: 'Maximum upload slots per torrent' },
        ],
    },
    {
        id: 'speed',
        label: 'Speed',
        prefs: [
            { key: 'dl_limit', label: 'Download limit', hint: BYTES_PER_S },
            { key: 'up_limit', label: 'Upload limit', hint: BYTES_PER_S },
            { key: 'alt_dl_limit', label: 'Alternative download limit', hint: BYTES_PER_S },
            { key: 'alt_up_limit', label: 'Alternative upload limit', hint: BYTES_PER_S },
            { key: 'limit_utp_rate', label: 'Apply limits to uTP' },
            { key: 'limit_tcp_overhead', label: 'Apply limits to transport overhead' },
            { key: 'limit_lan_peers', label: 'Apply limits to LAN peers' },
            { key: 'scheduler_enabled', label: 'Schedule the alternative limits' },
        ],
    },
    {
        id: 'bittorrent',
        label: 'BitTorrent, queueing and share limits',
        prefs: [
            { key: 'dht', label: 'DHT' },
            { key: 'pex', label: 'Peer exchange (PeX)' },
            { key: 'lsd', label: 'Local peer discovery' },
            {
                key: 'encryption',
                label: 'Encryption',
                options: [
                    { value: 0, label: 'Allow' },
                    { value: 1, label: 'Require' },
                    { value: 2, label: 'Disable' },
                ],
            },
            { key: 'anonymous_mode', label: 'Anonymous mode' },
            { key: 'queueing_enabled', label: 'Torrent queueing' },
            { key: 'max_active_downloads', label: 'Maximum active downloads' },
            { key: 'max_active_uploads', label: 'Maximum active uploads' },
            { key: 'max_active_torrents', label: 'Maximum active torrents' },
            { key: 'dont_count_slow_torrents', label: 'Do not count slow torrents' },
            { key: 'max_ratio_enabled', label: 'Stop seeding at ratio' },
            { key: 'max_ratio', label: 'Ratio' },
            { key: 'max_seeding_time_enabled', label: 'Stop seeding after a time' },
            { key: 'max_seeding_time', label: 'Seeding time', hint: 'minutes' },
            {
                key: 'max_ratio_act',
                label: 'When a share limit is reached',
                hint: '"Remove with content" is not offered: GoonHub never deletes media on its own',
                options: [
                    { value: 0, label: 'Stop torrent' },
                    { value: 1, label: 'Remove torrent (keep files)' },
                    { value: 2, label: 'Enable super seeding' },
                ],
            },
        ],
    },
    {
        id: 'advanced',
        label: 'Advanced',
        prefs: [
            {
                key: 'disk_io_type',
                label: 'Disk I/O type',
                hint: 'restart of qBittorrent needed',
                options: [
                    { value: 0, label: 'Default' },
                    { value: 1, label: 'Memory mapped files' },
                    { value: 2, label: 'POSIX-compliant' },
                    { value: 3, label: 'Simple pread/pwrite' },
                ],
            },
            { key: 'memory_working_set_limit', label: 'Physical memory limit', hint: 'MiB' },
            { key: 'async_io_threads', label: 'Asynchronous I/O threads' },
            { key: 'hashing_threads', label: 'Hashing threads' },
            { key: 'file_pool_size', label: 'File pool size' },
            { key: 'checking_memory_use', label: 'Outstanding memory when checking', hint: 'MiB' },
            { key: 'enable_coalesce_read_write', label: 'Coalesce reads and writes' },
            {
                key: 'upload_choking_algorithm',
                label: 'Upload choking algorithm',
                options: [
                    { value: 0, label: 'Round-robin' },
                    { value: 1, label: 'Fastest upload' },
                    { value: 2, label: 'Anti-leech' },
                ],
            },
            {
                key: 'upload_slots_behavior',
                label: 'Upload slots behavior',
                options: [
                    { value: 0, label: 'Fixed slots' },
                    { value: 1, label: 'Upload rate based' },
                ],
            },
            {
                key: 'utp_tcp_mixed_mode',
                label: 'uTP-TCP mixed mode',
                options: [
                    { value: 0, label: 'Prefer TCP' },
                    { value: 1, label: 'Peer proportional' },
                ],
            },
            { key: 'recheck_completed_torrents', label: 'Recheck torrents on completion' },
            { key: 'announce_to_all_trackers', label: 'Announce to all trackers in a tier' },
            { key: 'announce_to_all_tiers', label: 'Announce to all tiers' },
            { key: 'resolve_peer_countries', label: 'Resolve peer countries' },
        ],
    },
];

/** Keys of the curated groups. */
export const CURATED_PREFERENCE_KEYS: ReadonlySet<string> = new Set(
    QBITTORRENT_PREFERENCE_GROUPS.flatMap((g) => g.prefs.map((p) => p.key)),
);

/** Curated groups restricted to the keys qBittorrent reports (versions differ). */
export function presentPreferenceGroups(
    prefs: Record<string, unknown>,
    groups: readonly PreferenceGroup[] = QBITTORRENT_PREFERENCE_GROUPS,
): PreferenceGroup[] {
    return groups
        .map((g) => ({ ...g, prefs: g.prefs.filter((p) => p.key in prefs) }))
        .filter((g) => g.prefs.length > 0);
}

/** The changed keys of a draft, compared by JSON value. */
export function changedPreferences(
    original: Record<string, unknown>,
    draft: Record<string, unknown>,
): Record<string, unknown> {
    const out: Record<string, unknown> = {};
    for (const [k, v] of Object.entries(draft)) {
        if (JSON.stringify(v) !== JSON.stringify(original[k])) out[k] = v;
    }
    return out;
}

export type PreferenceKind = 'boolean' | 'number' | 'string' | 'json';

/** Field kind of a value. */
export function preferenceKind(value: unknown): PreferenceKind {
    if (typeof value === 'boolean') return 'boolean';
    if (typeof value === 'number') return 'number';
    if (typeof value === 'string') return 'string';
    return 'json';
}
