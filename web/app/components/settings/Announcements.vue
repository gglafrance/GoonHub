<script setup lang="ts">
import type { Announcement, AnnouncementInput } from '~/types/whatsNew';
import type SettingsAnnouncementsEditor from '~/components/settings/announcements/Editor.vue';

// Settings > Announcements (announcements:publish or announcements:manage, docs/WHATS_NEW.md):
// publish an announcement shown to every user in the What's new window, edit or delete one's
// own (publish) or any (manage).
const api = useApiWhatsNew();
const perms = useMyPermissions();
const whatsNewStore = useWhatsNewStore();
const { message, error, setMessage, setError } = useSettingsMessage();

const canPublish = computed(() => perms.has('announcements:publish'));

const list = ref<Announcement[]>([]);
const loading = ref(true);
const saving = ref(false);
const editing = ref<Announcement | null>(null);
const deleting = ref<Announcement | null>(null);
const createForm = ref<InstanceType<typeof SettingsAnnouncementsEditor> | null>(null);

async function load() {
    try {
        list.value = await api.listAnnouncements();
    } catch (e: unknown) {
        setError(e, 'Failed to load the announcements');
    } finally {
        loading.value = false;
    }
}

onMounted(load);

// Published, edited or deleted elsewhere
watch(() => whatsNewStore.version, load);

async function create(input: AnnouncementInput) {
    saving.value = true;
    try {
        await api.createAnnouncement(input);
        setMessage('Announcement published');
        createForm.value?.reset();
        await load();
    } catch (e: unknown) {
        setError(e, 'Failed to publish the announcement');
    } finally {
        saving.value = false;
    }
}

async function update(input: AnnouncementInput) {
    const target = editing.value;
    if (!target) return;
    saving.value = true;
    try {
        await api.updateAnnouncement(target.id, input);
        setMessage('Announcement saved');
        editing.value = null;
        await load();
    } catch (e: unknown) {
        setError(e, 'Failed to save the announcement');
    } finally {
        saving.value = false;
    }
}

async function confirmDelete() {
    const target = deleting.value;
    deleting.value = null;
    if (!target) return;
    try {
        await api.deleteAnnouncement(target.id);
        setMessage('Announcement deleted');
        if (editing.value?.id === target.id) editing.value = null;
        await load();
    } catch (e: unknown) {
        setError(e, 'Failed to delete the announcement');
    }
}
</script>

<template>
    <div class="space-y-9">
        <div v-if="message || error" class="space-y-3">
            <SettingsNotice v-if="message" tone="success" :message="message" />
            <SettingsNotice v-if="error" tone="error" :message="error" />
        </div>

        <SettingsSection
            v-if="canPublish"
            title="New announcement"
            description="Shown to every user on the What's new page and in its window, which opens on its own for those who did not turn that off."
        >
            <SettingsAnnouncementsEditor
                ref="createForm"
                class="p-4 sm:p-5"
                :saving="saving"
                @submit="create"
            />
        </SettingsSection>

        <SettingsSection title="Published" plain>
            <SettingsLoading v-if="loading" :rows="2" />
            <p
                v-else-if="list.length === 0"
                class="settings-panel text-dim px-5 py-8 text-center text-[13px]"
            >
                No announcement yet.
            </p>
            <div v-else class="space-y-4">
                <div v-for="a in list" :key="a.id" class="space-y-2">
                    <SettingsAnnouncementsEditor
                        v-if="editing?.id === a.id"
                        class="settings-panel p-4 sm:p-5"
                        :announcement="a"
                        :saving="saving"
                        @submit="update"
                        @cancel="editing = null"
                    />
                    <template v-else>
                        <WhatsNewAnnouncement :announcement="a" />
                        <div v-if="a.can_edit" class="flex justify-end gap-2">
                            <button type="button" class="settings-button" @click="editing = a">
                                <Icon name="heroicons:pencil-square" size="15" />
                                Edit
                            </button>
                            <button
                                type="button"
                                class="settings-button-danger"
                                @click="deleting = a"
                            >
                                <Icon name="heroicons:trash" size="15" />
                                Delete
                            </button>
                        </div>
                    </template>
                </div>
            </div>
        </SettingsSection>

        <UiConfirmModal
            :visible="!!deleting"
            title="Delete this announcement?"
            confirm-label="Delete"
            @close="deleting = null"
            @confirm="confirmDelete"
        >
            <p>
                <span class="text-white">{{ deleting?.title }}</span> disappears from every user's
                What's new.
            </p>
        </UiConfirmModal>
    </div>
</template>
