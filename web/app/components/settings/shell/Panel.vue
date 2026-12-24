<script setup lang="ts">
// Content of a settings page, by its key (settingsPageKey of utils/settingsTabs.ts).
defineProps<{ page: string }>();
</script>

<template>
    <SettingsAccount v-if="page === 'account'" />
    <SettingsPrivacy v-else-if="page === 'privacy'" />
    <SettingsPlayer v-else-if="page === 'player'" />
    <SettingsAppearance v-else-if="page === 'appearance'" />
    <SettingsAppearance v-else-if="page === 'appearance@instance'" instance />
    <SettingsAppGeneral v-else-if="page === 'app/general'" />
    <SettingsAppDisplay v-else-if="page === 'app/display'" />
    <SettingsAppSortDefaults v-else-if="page === 'app/sort-defaults'" />
    <SettingsAppCardTemplate v-else-if="page === 'app/card-template'" />
    <SettingsAppSearch v-else-if="page === 'app/search'" />
    <SettingsAppAdvanced v-else-if="page === 'app/advanced'" />
    <SettingsHomepage v-else-if="page === 'homepage'" />
    <SettingsNavigation v-else-if="page === 'navigation'" />
    <SettingsParsingRules v-else-if="page === 'parsing-rules'" />
    <SettingsTags v-else-if="page === 'tags@instance'" />
    <SettingsMarkerLabels v-else-if="page === 'marker-labels'" />
    <SettingsStorage v-else-if="page === 'storage'" />
    <SettingsHealth v-else-if="page === 'health'" />
    <SettingsDuplicates v-else-if="page === 'duplicates'" />
    <SettingsTracklists v-else-if="page === 'tracklists'" />
    <SettingsTrash v-else-if="page === 'trash'" />
    <SettingsJobsManual v-else-if="page === 'jobs/manual'" />
    <SettingsJobsHistoryTab v-else-if="page === 'jobs/history'" />
    <SettingsJobsFailing v-else-if="page === 'jobs/failing'" />
    <SettingsJobsDLQ v-else-if="page === 'jobs/dlq'" />
    <SettingsJobsWorkers v-else-if="page === 'jobs/workers'" />
    <SettingsJobsScheduling v-else-if="page === 'jobs/scheduling'" />
    <SettingsJobsProcessing v-else-if="page === 'jobs/processing'" />
    <SettingsJobsTriggers v-else-if="page === 'jobs/triggers'" />
    <SettingsJobsRetry v-else-if="page === 'jobs/retry'" />
    <SettingsWorkers v-else-if="page === 'workers'" />
    <SettingsUsers v-else-if="page.startsWith('users/')" :section="page.slice(6)" />
    <SettingsAudit v-else-if="page === 'audit'" />
    <SettingsTvGeneral v-else-if="page === 'tv/general'" />
    <TvManageManager v-else-if="page === 'tv/channels'" scope="instance" />
    <SettingsSwipeMatch v-else-if="page === 'swipe-match'" />
    <SettingsPmv v-else-if="page === 'pmv'" />
    <SettingsDuels v-else-if="page === 'duels'" />
    <SettingsLibraryMap v-else-if="page === 'library-map'" />
    <SettingsAnnouncements v-else-if="page === 'announcements'" />
    <SettingsEmotes v-else-if="page === 'emotes'" />
    <SettingsWebhooks v-else-if="page === 'webhooks'" />
    <SettingsTorrentsIntegration v-else-if="page === 'torrents/integration'" />
    <SettingsTorrentsQBittorrent v-else-if="page === 'torrents/qbittorrent'" />
    <SettingsTorrentsLibrary v-else-if="page === 'torrents/library'" />
    <SettingsTorrentsSeeding v-else-if="page === 'torrents/seeding'" />
    <SettingsTorrentsOperations v-else-if="page === 'torrents/operations'" />
    <SettingsTorrentsPreviews v-else-if="page === 'torrents/previews'" />
    <SettingsTorrentsTrackers v-else-if="page === 'torrents/trackers'" />
</template>
