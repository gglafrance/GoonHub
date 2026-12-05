<script setup lang="ts">
// qBittorrent preferences (torrents:client_settings): curated groups and a raw editor for the
// other keys. Only the changed keys are sent. Keys that would cut GoonHub's connection are
// read-only, secrets are write-only, and changes that would make qBittorrent move files are
// refused by the server (TORRENT_UNSAFE).
import type { TorrentPreferences } from '~/types/torrents';

const api = useApiTorrents();
const { message, error, clearMessages } = useSettingsMessage();

const loading = ref(true);
const saving = ref(false);
const data = ref<TorrentPreferences | null>(null);
const draft = ref<Record<string, unknown>>({});
const secrets = ref<Record<string, string>>({});

function fill(p: TorrentPreferences) {
    data.value = p;
    draft.value = JSON.parse(JSON.stringify(p.preferences));
    secrets.value = {};
}

onMounted(async () => {
    try {
        fill(await api.getPreferences());
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the qBittorrent preferences';
    } finally {
        loading.value = false;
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
const changeCount = computed(() => Object.keys(changes.value).length);

function setValue(key: string, value: unknown) {
    draft.value = { ...draft.value, [key]: value };
}

async function save() {
    if (!changeCount.value) return;
    clearMessages();
    saving.value = true;
    try {
        fill(await api.setPreferences(changes.value));
        message.value = 'qBittorrent preferences saved';
    } catch (e) {
        const code = (e as { body?: { code?: string } }).body?.code;
        const text = e instanceof Error ? e.message : 'Failed to save the preferences';
        error.value = code === 'TORRENT_UNSAFE' ? `Refused to protect your files: ${text}` : text;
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
        <template v-else-if="data">
            <div v-for="g in groups" :key="g.id" class="glass-panel p-5">
                <h3 class="mb-3 text-sm font-semibold text-white">{{ g.label }}</h3>
                <div class="grid gap-x-6 gap-y-2.5 md:grid-cols-2">
                    <SettingsTorrentsQbittorrentField
                        v-for="p in g.prefs"
                        :key="p.key"
                        :def="p"
                        :value="draft[p.key]"
                        :locked="locked.has(p.key)"
                        @update="setValue(p.key, $event)"
                    />
                </div>
            </div>
            <SettingsTorrentsQbittorrentRaw
                v-model:secrets="secrets"
                :draft="draft"
                :locked="locked"
                :secret-keys="data.secret_keys"
                @update="setValue"
            />
            <div
                class="sticky bottom-[calc(1rem+var(--app-bottom-clear,0px))] flex items-center
                    justify-end gap-3"
            >
                <span v-if="changeCount" class="text-dim text-[11px]">
                    {{ changeCount }} change{{ changeCount === 1 ? '' : 's' }}
                </span>
                <button
                    type="button"
                    class="text-dim text-xs hover:text-white disabled:opacity-40"
                    :disabled="!changeCount || saving"
                    @click="fill(data)"
                >
                    Discard
                </button>
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                        text-white disabled:opacity-40"
                    :disabled="!changeCount || saving"
                    @click="save"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
            </div>
        </template>
    </div>
</template>
