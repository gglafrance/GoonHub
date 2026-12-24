<script setup lang="ts">
// Live state behind the header items, started once whatever the user's layout: an item can be
// hidden, put in a folder or shown twice (the settings preview) and still have its badge.
// Social summary (friend requests, the header avatar), messages (unread count, toasts),
// presence (also reports this tab's activity), public lobby count (Together), the Watch later
// queue (count badge, state of the cards), the saved mosaics (Add to mosaic), the friends feed (unread badge), What's new (the unread dot, and the window it opens
// after an update) and the header layout itself. Refreshes them all when the live stream comes
// back.
const perms = useMyPermissions();
const jobStatusStore = useJobStatusStore();
const socialStore = useSocialStore();
const messagesStore = useMessagesStore();
const presenceStore = usePresenceStore();
const togetherLobbies = useTogetherLobbiesStore();
const navLayoutStore = useNavLayoutStore();
const torrentsStore = useTorrentsStore();
const whatsNewStore = useWhatsNewStore();
const watchLater = useWatchLaterStore();
const feedStore = useFeedStore();
// Invitations to collaborate on playlists (count, toasts; docs/COLLABORATIVE_PLAYLISTS.md)
const playlistInvites = usePlaylistInvitesStore();
// Saved mosaics: the list of the "Add to mosaic" menus and their toasts (docs/MOSAIC.md)
const mosaics = useMosaicsStore();
// Swipe Match: invitations (badge, toasts) and match toasts (docs/SWIPE_MATCH.md)
const swipeStore = useSwipeStore();

// Whether PMVs are turned on (docs/PMV.md)
const pmv = usePmvStore();
// Library map: whether it is on, and its changes (docs/LIBRARY_MAP.md)
const libraryMap = useLibraryMapStore();
// Whether the duels and the tier lists are on (nav entries, ranks; docs/DUELS.md)
const duels = useDuelsStore();
// Whether there is a TV: its entry is hidden while it is off (docs/TV_CHANNELS.md)
const tv = useTvStore();

const canTogether = computed(() => perms.has('goon2gether:use'));
// qBittorrent integration state: the Torrents entry is hidden while it is disabled
const canTorrents = computed(() => perms.has('torrents:view'));

watch(
    canTorrents,
    (can) => {
        if (can) torrentsStore.startStatus();
        else torrentsStore.stopStatus();
    },
    { immediate: true },
);

// torrent toasts (completed, imported, errors, disk guard) while the integration is on
const torrentToasts = useTorrentToastsStore();
watch(
    () => canTorrents.value && torrentsStore.enabled,
    (on) => {
        if (on) torrentToasts.start();
        else torrentToasts.stop();
    },
    { immediate: true },
);

onMounted(() => {
    socialStore.start();
    messagesStore.start();
    presenceStore.start();
    navLayoutStore.start();
    whatsNewStore.start();
    void duels.ensureLoaded();
});

watch(
    canTogether,
    (can) => {
        if (can) togetherLobbies.start();
        else togetherLobbies.stop();
    },
    { immediate: true },
);

watch(
    () => watchLater.canUse,
    (can) => {
        if (can) watchLater.start();
        else watchLater.stop();
    },
    { immediate: true },
);

// Friends activity feed: unread badge of the Feed entry (docs/ACTIVITY_FEED.md)
watch(
    () => feedStore.canView,
    (can) => {
        if (can) feedStore.start();
        else feedStore.stop();
    },
    { immediate: true },
);

// Invitations to collaborate on playlists
watch(
    () => playlistInvites.canCollaborate,
    (can) => {
        if (can) playlistInvites.start();
        else playlistInvites.stop();
    },
    { immediate: true },
);

// PMV: the entry is hidden while the instance turned the feature off
watch(
    () => pmv.canUse,
    (can) => {
        if (can) void pmv.refresh();
    },
    { immediate: true },
);

// Saved mosaics: followed once loaded (the menus and the hub load them)
watch(
    () => mosaics.canSave,
    (can) => {
        if (can) mosaics.start();
        else mosaics.stop();
    },
    { immediate: true },
);

watch(
    () => swipeStore.canUse,
    (can) => {
        if (can) swipeStore.start();
        else swipeStore.stop();
    },
    { immediate: true },
);

// Library map: the Map entry is hidden while it is turned off
watch(
    () => libraryMap.allowed,
    (can) => {
        if (can) libraryMap.start();
        else libraryMap.stop();
    },
    { immediate: true },
);

watch(
    () => tv.canWatch,
    (can) => {
        if (can) tv.start();
        else tv.stop();
    },
    { immediate: true },
);

onBeforeUnmount(() => {
    swipeStore.stop();
    libraryMap.stop();
    tv.stop();
    mosaics.stop();
    feedStore.stop();
    socialStore.stop();
    messagesStore.stop();
    presenceStore.stop();
    togetherLobbies.stop();
    navLayoutStore.stop();
    torrentsStore.stopStatus();
    torrentToasts.stop();
    whatsNewStore.stop();
    watchLater.stop();
    playlistInvites.stop();
});

// Events may have been missed while the stream was down
watch(
    () => jobStatusStore.lastReconnectedAt,
    () => {
        socialStore.refresh();
        messagesStore.reconnected();
        presenceStore.refresh();
        navLayoutStore.refresh();
        whatsNewStore.refresh();
        void duels.refresh();
        if (canTogether.value) togetherLobbies.refresh();
        torrentsStore.reconnected();
        if (watchLater.canUse) watchLater.refresh();
        if (feedStore.canView) feedStore.refresh();
        if (playlistInvites.canCollaborate) playlistInvites.refresh();
        if (mosaics.canSave) mosaics.reconnected();
        if (swipeStore.canUse) swipeStore.reconnected();
        libraryMap.refresh();
        if (tv.canWatch) tv.refresh();
    },
);
</script>

<template>
    <MessagesToasts />
    <TorrentsToasts v-if="canTorrents" />
    <PlaylistCollabToasts v-if="playlistInvites.canCollaborate" />
    <MosaicToasts v-if="mosaics.canUse" />
    <MatchToasts v-if="swipeStore.canUse" />
    <WhatsNewModal />
</template>
