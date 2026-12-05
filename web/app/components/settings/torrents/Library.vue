<script setup lang="ts">
// Settings > Torrents > Library (torrents:link, docs/TORRENTS.md): linking of torrent files to
// library scenes (auto link, backfill), auto-import of completed torrents, metadata inheritance
// and deletion sync. One Save for the settings; the backfill acts at once. Works while the
// integration is disabled.
import type { TorrentLinkSettings } from '~/types/torrentLink';

const api = useApiTorrentLink();
const { message, error, clearMessages } = useSettingsMessage();

const loading = ref(true);
const saving = ref(false);
const form = ref<TorrentLinkSettings | null>(null);
const saved = ref('');
const defaultExtensions = ref<string[]>([]);
const trackers = ref<string[]>([]);

function fill(s: TorrentLinkSettings) {
    defaultExtensions.value = s.default_extensions ?? [];
    trackers.value = s.trackers ?? [];
    const body = linkSettingsBody(s);
    form.value = body;
    saved.value = JSON.stringify(linkSettingsBody(body));
}

const dirty = computed(
    () => !!form.value && JSON.stringify(linkSettingsBody(form.value)) !== saved.value,
);

onMounted(async () => {
    try {
        fill(await api.getSettings());
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the library settings';
    } finally {
        loading.value = false;
    }
});

async function save() {
    if (!form.value) return;
    clearMessages();
    saving.value = true;
    try {
        fill(await api.updateSettings(linkSettingsBody(form.value)));
        message.value = 'Library settings saved';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the library settings';
    } finally {
        saving.value = false;
    }
}
</script>

<template>
    <div class="space-y-5">
        <div
            v-if="message"
            class="border-emerald/20 bg-emerald/5 text-emerald rounded-lg border px-3 py-2 text-xs"
        >
            {{ message }}
        </div>
        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <div v-if="loading" class="text-dim py-8 text-center text-xs">Loading...</div>
        <template v-else-if="form">
            <div class="glass-panel space-y-4 p-5">
                <div>
                    <h3 class="text-sm font-semibold text-white">Linking</h3>
                    <p class="text-dim mt-0.5 text-[11px]">
                        Torrent files are linked to the library scenes they are, so that a scene
                        knows its torrent and a torrent its scenes. Linking only records the
                        relation: no file is ever moved, renamed or modified.
                    </p>
                </div>
                <div class="flex items-center justify-between gap-3">
                    <div>
                        <p class="text-xs text-white">Link automatically on sync</p>
                        <p class="text-dim text-[11px]">
                            New and completed torrents are matched by path with the library.
                        </p>
                    </div>
                    <UiToggle v-model="form.auto_link" />
                </div>
                <SettingsTorrentsLibraryBackfill />
            </div>
            <SettingsTorrentsLibraryAutoImport
                v-model:enabled="form.auto_import"
                v-model:extensions="form.import_extensions"
                :defaults="defaultExtensions"
            />
            <SettingsTorrentsLibraryInheritance v-model="form.inheritance" :trackers="trackers" />
            <SettingsTorrentsLibraryDeletionSync v-model="form.deletion_sync" />
            <div class="flex items-center justify-end gap-3">
                <span v-if="dirty" class="text-dim text-[11px]">Unsaved changes</span>
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                        text-white disabled:opacity-40"
                    :disabled="saving || !dirty"
                    @click="save"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
            </div>
        </template>
    </div>
</template>
