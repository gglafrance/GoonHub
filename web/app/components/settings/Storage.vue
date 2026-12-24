<script setup lang="ts">
import type { StoragePath } from '~/types/storage';

const { formatDate } = useDateFormatter();

const { fetchStoragePaths, deleteStoragePath } = useApi();
const { message, error, clearMessages } = useSettingsMessage();
const { formatSize } = useFormatter();

const loading = ref(false);
const storagePaths = ref<StoragePath[]>([]);

// Modal state
const showModal = ref(false);
const editPath = ref<StoragePath | null>(null);

const loadStoragePaths = async () => {
    loading.value = true;
    clearMessages();
    try {
        const data = await fetchStoragePaths();
        storagePaths.value = data.storage_paths;
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load the folders';
    } finally {
        loading.value = false;
    }
};

onMounted(async () => {
    await loadStoragePaths();
});

const openCreate = () => {
    editPath.value = null;
    showModal.value = true;
};

const openEdit = (path: StoragePath) => {
    editPath.value = path;
    showModal.value = true;
};

const handleSaved = () => {
    showModal.value = false;
    message.value = editPath.value ? 'Folder updated' : 'Folder added';
    loadStoragePaths();
};

const handleDelete = async (path: StoragePath) => {
    if (!confirm(`Remove "${path.name}" from GoonHub? Its files stay on the disk.`)) {
        return;
    }
    clearMessages();
    try {
        await deleteStoragePath(path.id);
        message.value = 'Folder removed';
        loadStoragePaths();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to remove the folder';
    }
};

const formatStorageDate = (dateStr: string): string => formatDate(dateStr);
</script>

<template>
    <div class="space-y-9">
        <SettingsNotice v-if="message" tone="success" :message="message" />
        <SettingsNotice v-if="error" tone="error" :message="error" />

        <SettingsSection
            title="Video folders"
            description="GoonHub plays the videos where they are: nothing is copied between folders."
        >
            <template #actions>
                <button class="settings-button-primary" @click="openCreate">
                    <Icon name="heroicons:plus" size="16" />
                    Add folder
                </button>
            </template>

            <SettingsLoading v-if="loading && !storagePaths.length" :rows="3" />
            <p v-else-if="!storagePaths.length" class="text-dim px-5 py-8 text-center text-sm">
                No folder yet
            </p>
            <template v-else>
                <div
                    v-for="path in storagePaths"
                    :key="path.id"
                    class="flex flex-wrap items-center gap-x-6 gap-y-3 px-4 py-4 sm:px-5"
                >
                    <div class="min-w-0 flex-1 basis-60">
                        <div class="flex flex-wrap items-center gap-2">
                            <span class="text-sm font-medium text-white">{{ path.name }}</span>
                            <span
                                v-if="path.is_default"
                                class="bg-emerald/12 text-emerald rounded-full px-2 py-0.5 text-xs
                                    font-medium"
                                title="Uploaded videos are stored here"
                            >
                                Default
                            </span>
                            <span
                                v-if="path.read_only"
                                class="inline-flex items-center gap-1 rounded-full bg-white/8 px-2
                                    py-0.5 text-xs font-medium text-white/80"
                                title="GoonHub never modifies the files of this folder"
                            >
                                <Icon name="heroicons:lock-closed" size="12" />
                                Read-only
                            </span>
                        </div>
                        <p class="text-dim mt-0.5 font-mono text-[13px] break-all">
                            {{ path.path }}
                        </p>
                        <p class="text-dim mt-0.5 text-xs">
                            Added {{ formatStorageDate(path.created_at) }}
                        </p>
                    </div>
                    <div v-if="path.disk_usage" class="w-full sm:w-52">
                        <div class="h-1.5 overflow-hidden rounded-full bg-white/8">
                            <div
                                class="h-full rounded-full"
                                :class="path.disk_usage.used_pct > 90 ? 'bg-lava' : 'bg-emerald'"
                                :style="{ width: `${Math.min(path.disk_usage.used_pct, 100)}%` }"
                            />
                        </div>
                        <p class="text-dim mt-1.5 text-xs tabular-nums">
                            {{ formatSize(path.disk_usage.used_bytes) }} of
                            {{ formatSize(path.disk_usage.total_bytes) }} used ({{
                                path.disk_usage.used_pct.toFixed(1)
                            }}%)
                        </p>
                    </div>
                    <div class="flex shrink-0 gap-2">
                        <button class="settings-button" @click="openEdit(path)">Edit</button>
                        <button
                            v-if="storagePaths.length > 1"
                            class="settings-button-danger"
                            @click="handleDelete(path)"
                        >
                            Remove
                        </button>
                    </div>
                </div>
            </template>
        </SettingsSection>

        <SettingsSection title="Add a folder from another disk">
            <ol class="text-dim list-inside list-decimal space-y-1.5 px-4 py-4 text-[13px] sm:px-5">
                <li>Mount the disk in the GoonHub container, with a Docker Compose volume.</li>
                <li>
                    Add the folder here, with its path in the container (for example
                    <code class="text-white/80">/app/external/movies</code>).
                </li>
                <li>Scan the library from Jobs, in the Run tab, to find its videos.</li>
            </ol>
        </SettingsSection>

        <SettingsStoragePathModal
            :visible="showModal"
            :storage-path="editPath"
            @close="showModal = false"
            @saved="handleSaved"
        />
    </div>
</template>
