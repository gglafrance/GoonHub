<script setup lang="ts">
// GoonHub side of the integration: toggle, connection, path mappings and defaults. Saving
// applies at once (the sync starts or stops without a restart).
import type { StoragePath } from '~/types/storage';
import type {
    TorrentCategory,
    TorrentIntegrationStatus,
    TorrentSettingsUpdate,
    TorrentSettingsView,
} from '~/types/torrents';

const api = useApiTorrents();
const { fetchStoragePaths } = useApiStorage();
const { message, error, clearMessages } = useSettingsMessage();
const torrentsStore = useTorrentsStore();

const loading = ref(true);
const saving = ref(false);
const view = ref<TorrentSettingsView | null>(null);
const status = ref<TorrentIntegrationStatus | null>(null);
const storagePaths = ref<StoragePath[]>([]);
const categories = ref<TorrentCategory[]>([]);
const form = ref<TorrentSettingsUpdate>({
    enabled: false,
    base_url: '',
    username: '',
    poll_interval_ms: 2000,
    default_category: 'goonhub',
    default_storage_path_id: null,
    path_mappings: [],
});
const password = ref('');
const clearPassword = ref(false);

function fill(v: TorrentSettingsView) {
    view.value = v;
    form.value = {
        enabled: v.enabled,
        base_url: v.base_url,
        username: v.username,
        poll_interval_ms: v.poll_interval_ms,
        default_category: v.default_category,
        default_storage_path_id: v.default_storage_path_id,
        path_mappings: v.path_mappings.map((m) => ({ ...m })),
    };
    password.value = '';
    clearPassword.value = false;
}

onMounted(async () => {
    try {
        const [res, paths] = await Promise.all([api.getSettings(), fetchStoragePaths()]);
        fill(res.settings);
        status.value = res.status;
        storagePaths.value = paths.storage_paths;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the torrent settings';
    } finally {
        loading.value = false;
    }
});

const mappedPaths = computed(() => {
    const ids = new Set(form.value.path_mappings.map((m) => m.storage_path_id));
    return storagePaths.value.filter((p) => ids.has(p.id));
});

async function save() {
    clearMessages();
    saving.value = true;
    try {
        const body: TorrentSettingsUpdate = { ...form.value };
        if (password.value) body.password = password.value;
        if (clearPassword.value) body.clear_password = true;
        if (!mappedPaths.value.some((p) => p.id === body.default_storage_path_id)) {
            body.default_storage_path_id = null;
        }
        const res = await api.updateSettings(body);
        fill(res.settings);
        status.value = res.status;
        torrentsStore.status = res.status;
        message.value = 'Torrent settings saved';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the torrent settings';
    } finally {
        saving.value = false;
    }
}

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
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
        <template v-else>
            <div class="glass-panel space-y-4 p-5">
                <div class="flex items-center justify-between gap-3">
                    <div>
                        <h3 class="text-sm font-semibold text-white">qBittorrent integration</h3>
                        <p class="text-dim mt-0.5 text-[11px]">
                            Manage the torrents of a qBittorrent WebUI from GoonHub. GoonHub never
                            moves torrent data and keeps files when removing a torrent unless
                            explicitly asked.
                        </p>
                    </div>
                    <UiToggle v-model="form.enabled" />
                </div>
                <SettingsTorrentsIntegrationStatus :status="status" />
                <SettingsTorrentsIntegrationConnection
                    v-model:form="form"
                    v-model:password="password"
                    v-model:clear-password="clearPassword"
                    :view="view"
                    @categories="categories = $event"
                />
            </div>
            <SettingsTorrentsIntegrationMappings
                v-model="form.path_mappings"
                :storage-paths="storagePaths"
            />
            <div class="glass-panel grid gap-3 p-5 md:grid-cols-3">
                <label class="text-dim text-[11px]">
                    Default category
                    <input v-model="form.default_category" list="qbt-categories" :class="input" />
                    <datalist id="qbt-categories">
                        <option v-for="c in categories" :key="c.name" :value="c.name" />
                    </datalist>
                </label>
                <label class="text-dim text-[11px]">
                    Default storage path for new torrents
                    <select v-model="form.default_storage_path_id" :class="input">
                        <option :value="null">First mapped path</option>
                        <option v-for="p in mappedPaths" :key="p.id" :value="p.id">
                            {{ p.name }}
                        </option>
                    </select>
                </label>
                <label class="text-dim text-[11px]">
                    Poll interval (ms)
                    <input
                        v-model.number="form.poll_interval_ms"
                        type="number"
                        min="500"
                        max="60000"
                        step="500"
                        :class="input"
                    />
                </label>
            </div>
            <div class="flex justify-end">
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                        text-white disabled:opacity-40"
                    :disabled="saving"
                    @click="save"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
            </div>
        </template>
    </div>
</template>
