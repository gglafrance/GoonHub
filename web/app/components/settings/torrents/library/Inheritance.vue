<script setup lang="ts">
// Metadata inheritance: what a scene newly imported from a completed torrent takes from it
// (category and tags as tags, tracker rules, comment as source URL, torrent name).
import type { TorrentInheritanceRules, TorrentNameUse } from '~/types/torrentLink';

defineProps<{ trackers: string[] }>();
const rules = defineModel<TorrentInheritanceRules>({ required: true });

const nameOptions: { value: TorrentNameUse; label: string }[] = [
    { value: 'off', label: 'Ignore' },
    { value: 'title', label: 'Title' },
    { value: 'description', label: 'Description' },
];
</script>

<template>
    <SettingsSection
        title="Metadata inheritance"
        description="Only for scenes newly imported from a completed torrent. Existing scenes and linked files never change."
    >
        <SettingsSwitch v-model="rules.category_as_tag" label="qBittorrent category as a tag" />
        <SettingsSwitch v-model="rules.tags_as_tags" label="qBittorrent tags as tags" />
        <SettingsText
            v-model="rules.tag_prefix"
            label="Tag prefix"
            hint="Added before the inherited category and tags. May be empty."
            placeholder="qbt:"
        />
        <SettingsSwitch
            v-model="rules.comment_as_source_url"
            label="Torrent comment as source URL"
            hint="When the comment is a link."
        />
        <SettingsChoice
            v-model="rules.torrent_name"
            label="Torrent name"
            hint="What becomes of it on the scene."
            :options="nameOptions"
        />
        <SettingsTorrentsLibraryTrackerRules v-model="rules.tracker_rules" :trackers="trackers" />
    </SettingsSection>
</template>
