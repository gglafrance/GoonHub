<script setup lang="ts">
// Settings > Torrents > Library (torrents:link, docs/TORRENTS.md): linking of torrent files to
// library scenes (auto link, backfill), auto-import of completed torrents, metadata inheritance
// and deletion sync. The backfill acts at once. Works while the integration is disabled.
import type { TorrentLinkSettings } from '~/types/torrentLink';

const api = useApiTorrentLink();
const defaultExtensions = ref<string[]>([]);
const trackers = ref<string[]>([]);

function toForm(s: TorrentLinkSettings) {
    defaultExtensions.value = s.default_extensions ?? [];
    trackers.value = s.trackers ?? [];
    return linkSettingsBody(s);
}
const { form, loadError } = useSettingsObject<TorrentLinkSettings>({
    load: async () => toForm(await api.getSettings()),
    save: async (value) => toForm(await api.updateSettings(linkSettingsBody(value))),
});
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" />
    <div v-else class="space-y-9">
        <SettingsSection
            title="Linking"
            description="A scene knows its torrent and a torrent its scenes. No file is ever moved, renamed or modified."
        >
            <SettingsSwitch
                v-model="form.auto_link"
                label="Link automatically on sync"
                hint="New and completed torrents are matched by path with the library."
            />
            <SettingsTorrentsLibraryBackfill />
        </SettingsSection>
        <SettingsTorrentsLibraryAutoImport
            v-model:enabled="form.auto_import"
            v-model:extensions="form.import_extensions"
            :defaults="defaultExtensions"
        />
        <SettingsTorrentsLibraryInheritance v-model="form.inheritance" :trackers="trackers" />
        <SettingsTorrentsLibraryDeletionSync v-model="form.deletion_sync" />
    </div>
</template>
