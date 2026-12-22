<script setup lang="ts">
import type { NavLayout } from '~/types/navLayout';

// Settings > Menu: the per-account layout of the two header bars (docs/NAVIGATION.md).
// The draft is edited with drag and drop or the toolbar of the selected entry, previewed live,
// and stored with the save bar. Only the items the user has the permission for are offered.
const perms = useMyPermissions();
const store = useNavLayoutStore();

const loading = ref(true);
const saving = ref(false);
const error = ref('');
const baseline = ref<NavLayout>(completeNavLayout(null, perms.has));
const draft = ref<NavLayout>(cloneNavLayout(baseline.value));
// Reset to default was clicked: saving deletes the stored layout (later defaults then apply)
const pendingReset = ref(false);
const editor = provideNavLayoutEditor(draft);

const dirty = computed(() => pendingReset.value || !sameNavLayout(draft.value, baseline.value));

function syncFromStore() {
    baseline.value = completeNavLayout(store.layout, perms.has);
    draft.value = cloneNavLayout(baseline.value);
    pendingReset.value = false;
}

async function load() {
    loading.value = true;
    await store.refresh();
    syncFromStore();
    loading.value = false;
}

// Changed from another tab or device: follow it unless there are unsaved changes
watch(
    () => store.layout,
    () => {
        if (!dirty.value && !saving.value) syncFromStore();
    },
);

async function save() {
    error.value = '';
    saving.value = true;
    try {
        const isDefault = sameNavLayout(draft.value, completeNavLayout(null, perms.has));
        if (pendingReset.value && isDefault) await store.reset();
        else await store.save(draft.value);
        syncFromStore();
    } finally {
        saving.value = false;
    }
}

function discard() {
    error.value = '';
    draft.value = cloneNavLayout(baseline.value);
    pendingReset.value = false;
    editor.select(null);
}

function resetToDefault() {
    draft.value = completeNavLayout(null, perms.has);
    pendingReset.value = store.customized;
    editor.select(null);
}

function newFolder() {
    error.value = '';
    const id = nextNavFolderId(draft.value);
    const next = createNavFolder(draft.value, 'New folder', 'heroicons:folder', {
        bar: 'nav',
        zone: 'right',
    });
    if (next === draft.value) {
        error.value = `At most ${MAX_NAV_FOLDERS} folders`;
        return;
    }
    draft.value = next;
    editor.select(NAV_FOLDER_REF_PREFIX + id);
}

useSettingsForm({ dirty: () => dirty.value, save, discard });
onMounted(load);
</script>

<template>
    <SettingsLoading v-if="loading" />
    <div v-else class="space-y-9">
        <SettingsNotice v-if="error" tone="error" :message="error" />
        <SettingsNavigationPreview class="max-sm:hidden" :layout="draft" />

        <SettingsSection
            title="Layout"
            description="Drag an item to move it, or select it for more actions."
        >
            <template #actions>
                <button type="button" class="settings-button" @click="resetToDefault">
                    <Icon name="heroicons:arrow-uturn-left" size="15" />
                    Reset
                </button>
                <button type="button" class="settings-button" @click="newFolder">
                    <Icon name="heroicons:folder-plus" size="15" />
                    New folder
                </button>
            </template>
            <SettingsNavigationBarEditor bar="top" />
            <SettingsNavigationBarEditor bar="nav" />
            <SettingsNavigationHiddenTray />
        </SettingsSection>

        <SettingsNavigationToolbar />
        <SettingsNavigationMobileSummary :layout="draft" />
    </div>
</template>
