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

/** What is edited; the password is write-only, sent when typed or cleared. */
type Form = Omit<TorrentSettingsUpdate, 'password' | 'clear_password'> & {
    password: string;
    clear_password: boolean;
};

const api = useApiTorrents();
const { fetchStoragePaths } = useApiStorage();
const torrentsStore = useTorrentsStore();

const view = ref<TorrentSettingsView | null>(null);
const status = ref<TorrentIntegrationStatus | null>(null);
const storagePaths = ref<StoragePath[]>([]);
const categories = ref<TorrentCategory[]>([]);

function toForm(v: TorrentSettingsView): Form {
    view.value = v;
    return {
        enabled: v.enabled,
        base_url: v.base_url,
        username: v.username,
        poll_interval_ms: v.poll_interval_ms,
        default_category: v.default_category,
        default_storage_path_id: v.default_storage_path_id,
        path_mappings: v.path_mappings.map((m) => ({ ...m })),
        password: '',
        clear_password: false,
    };
}

const mapped = (value: Pick<Form, 'path_mappings'>) => {
    const ids = new Set(value.path_mappings.map((m) => m.storage_path_id));
    return storagePaths.value.filter((p) => ids.has(p.id));
};

const { form, loadError } = useSettingsObject<Form>({
    load: async () => {
        const [res, paths] = await Promise.all([api.getSettings(), fetchStoragePaths()]);
        status.value = res.status;
        storagePaths.value = paths.storage_paths;
        return toForm(res.settings);
    },
    save: async ({ password, clear_password, ...value }) => {
        const body: TorrentSettingsUpdate = { ...value };
        if (password) body.password = password;
        if (clear_password) body.clear_password = true;
        if (!mapped(value).some((p) => p.id === body.default_storage_path_id)) {
            body.default_storage_path_id = null;
        }
        const res = await api.updateSettings(body);
        status.value = res.status;
        torrentsStore.status = res.status;
        return toForm(res.settings);
    },
});
const mappedPaths = computed(() => (form.value ? mapped(form.value) : []));
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!form" />
    <div v-else class="space-y-9">
        <SettingsSection>
            <SettingsSwitch
                v-model="form.enabled"
                label="qBittorrent integration"
                hint="Manage the torrents of a qBittorrent WebUI from GoonHub. Torrent data is never moved, and files are kept when a torrent is removed unless you ask otherwise."
            />
            <SettingsTorrentsIntegrationStatus v-if="status" :status="status" />
        </SettingsSection>
        <SettingsTorrentsIntegrationConnection
            v-model:form="form"
            v-model:password="form.password"
            v-model:clear-password="form.clear_password"
            :view="view"
            @categories="categories = $event"
        />
        <SettingsTorrentsIntegrationMappings
            v-model="form.path_mappings"
            :storage-paths="storagePaths"
        />
        <SettingsSection title="New torrents and sync">
            <SettingsText
                v-model="form.default_category"
                label="Default category"
                hint="Category of the torrents added from GoonHub."
                list="qbt-categories"
            >
                <datalist id="qbt-categories">
                    <option v-for="c in categories" :key="c.name" :value="c.name" />
                </datalist>
            </SettingsText>
            <SettingsRow
                label="Default storage path"
                hint="Where new torrents are saved. Only the mapped paths can be chosen."
                for="torrents-default-path"
            >
                <select
                    id="torrents-default-path"
                    v-model="form.default_storage_path_id"
                    class="settings-select w-56 max-w-full"
                >
                    <option :value="null">First mapped path</option>
                    <option v-for="p in mappedPaths" :key="p.id" :value="p.id">{{ p.name }}</option>
                </select>
            </SettingsRow>
            <SettingsNumber
                v-model="form.poll_interval_ms"
                label="Poll interval"
                hint="How often GoonHub asks qBittorrent for news."
                unit="ms"
                :min="500"
                :max="60000"
                :step="500"
            />
        </SettingsSection>
    </div>
</template>
