// Registry of the tabs of the torrent page (pages/torrents/[id].vue; docs/TORRENTS.md,
// "Extension points"). A feature adds ONE entry to TORRENT_TABS:
//   { id: 'previews', label: 'Previews', icon: 'heroicons:photo', permission: 'torrents:preview',
//     order: 40, component: () => import('~/components/torrents/tabs/Previews.vue') },
// The component is self-contained (loads its own data): it receives the prop
// `torrent: TorrentDetail` and may emit `changed` to make the page reload the torrent. The tab
// is in the URL (?tab=<id>). Shown by `order` when the user has `permission` (none: every
// torrents:view holder). Tests in web/tests/torrentRegistries.test.ts.
import type { AsyncComponentLoader } from 'vue';
import type { PermissionName } from '~/types/permissions';

export interface TorrentTabDef {
    id: string;
    label: string;
    icon: string;
    permission?: PermissionName;
    order: number;
    component: AsyncComponentLoader;
}

export const TORRENT_TABS: TorrentTabDef[] = [
    {
        id: 'files',
        label: 'Files',
        icon: 'heroicons:folder-open',
        order: 10,
        component: () => import('~/components/torrents/tabs/Files.vue'),
    },
    {
        id: 'info',
        label: 'Info',
        icon: 'heroicons:information-circle',
        order: 20,
        component: () => import('~/components/torrents/tabs/Info.vue'),
    },
    {
        id: 'trackers',
        label: 'Trackers',
        icon: 'heroicons:signal',
        order: 30,
        component: () => import('~/components/torrents/tabs/Trackers.vue'),
    },
    {
        // files linked to library scenes, verification, adoption (link feature)
        id: 'library',
        label: 'Library',
        icon: 'heroicons:film',
        order: 40,
        component: () => import('~/components/torrents/tabs/Library.vue'),
    },
    {
        id: 'seeding',
        label: 'Seeding',
        icon: 'heroicons:arrow-up-circle',
        order: 60,
        component: () => import('~/components/torrents/tabs/Seeding.vue'),
    },
    {
        // previews feature: images first, gallery, video peeks (docs/TORRENTS.md "Previews")
        id: 'previews',
        label: 'Previews',
        icon: 'heroicons:photo',
        permission: 'torrents:preview',
        order: 50,
        component: () => import('~/components/torrents/tabs/Previews.vue'),
    },
];

/** Tabs the user can open, by order. */
export function visibleTorrentTabs(
    has: (permission: PermissionName) => boolean,
    tabs: readonly TorrentTabDef[] = TORRENT_TABS,
): TorrentTabDef[] {
    return tabs.filter((t) => !t.permission || has(t.permission)).sort((a, b) => a.order - b.order);
}
