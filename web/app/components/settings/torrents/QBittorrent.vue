<script setup lang="ts">
// qBittorrent preferences (torrents:client_settings): curated groups and a raw editor for the
// other keys. Only the changed keys are sent. Keys that would cut GoonHub's connection are
// read-only, secrets are write-only, and changes that would make qBittorrent move files are
// refused by the server (TORRENT_UNSAFE).
import type { TorrentPreferences } from '~/types/torrents';

const api = useApiTorrents();

const error = ref('');
/** The integration is off: there is nothing to read. */
const off = ref(false);
const data = ref<TorrentPreferences | null>(null);
const draft = ref<Record<string, unknown>>({});
const secrets = ref<Record<string, string>>({});

function fill(p: TorrentPreferences) {
    data.value = p;
    draft.value = JSON.parse(JSON.stringify(p.preferences));
    secrets.value = {};
}

const codeOf = (e: unknown) => (e as { body?: { code?: string } }).body?.code;

onMounted(async () => {
    try {
        fill(await api.getPreferences());
    } catch (e) {
        off.value = codeOf(e) === 'TORRENTS_DISABLED';
        error.value = e instanceof Error ? e.message : 'Failed to load the qBittorrent preferences';
    }
});

const groups = computed(() => (data.value ? presentPreferenceGroups(data.value.preferences) : []));
const locked = computed(() => new Set(data.value?.locked_keys ?? []));
const changes = computed(() => {
    if (!data.value) return {};
    const out = changedPreferences(data.value.preferences, draft.value);
    for (const [k, v] of Object.entries(secrets.value)) if (v) out[k] = v;
    return out;
});

function setValue(key: string, value: unknown) {
    draft.value = { ...draft.value, [key]: value };
}

useSettingsForm({
    dirty: () => Object.keys(changes.value).length > 0,
    save: async () => {
        try {
            fill(await api.setPreferences(changes.value));
        } catch (e) {
            const text = e instanceof Error ? e.message : 'Failed to save the preferences';
            throw new Error(
                codeOf(e) === 'TORRENT_UNSAFE' ? `Refused to protect your files: ${text}` : text,
            );
        }
    },
    discard: () => {
        if (data.value) fill(data.value);
    },
});
</script>

<template>
    <SettingsTorrentsDisabled
        v-if="off"
        what="its preferences can only be read and changed while GoonHub is connected."
    />
    <SettingsNotice v-else-if="error" tone="error" :message="error" />
    <SettingsLoading v-else-if="!data" :rows="8" />
    <div v-else class="space-y-9">
        <SettingsSection v-for="g in groups" :key="g.id" :title="g.label">
            <SettingsTorrentsQbittorrentField
                v-for="p in g.prefs"
                :key="p.key"
                :def="p"
                :value="draft[p.key]"
                :locked="locked.has(p.key)"
                @update="setValue(p.key, $event)"
            />
        </SettingsSection>
        <SettingsTorrentsQbittorrentRaw
            v-model:secrets="secrets"
            :draft="draft"
            :locked="locked"
            :secret-keys="data.secret_keys"
            @update="setValue"
        />
    </div>
</template>
