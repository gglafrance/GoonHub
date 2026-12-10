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
    <div class="space-y-3">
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

        <div v-if="canPublish" class="glass-panel space-y-3 p-5">
            <div>
                <h3 class="text-sm font-semibold text-white">New announcement</h3>
                <p class="text-dim mt-0.5 text-xs">
                    Shown to every user in the What's new window (it opens on its own for those who
                    did not turn that off) and on the What's new page.
                </p>
            </div>
            <SettingsAnnouncementsEditor ref="createForm" :saving="saving" @submit="create" />
        </div>

        <div class="glass-panel space-y-3 p-5">
            <div class="flex items-center gap-3">
                <h3 class="text-sm font-semibold text-white">Announcements</h3>
                <span class="text-dim font-mono text-[11px]">{{ list.length }}</span>
            </div>
            <div v-if="loading" class="flex justify-center py-6">
                <LoadingSpinner />
            </div>
            <p v-else-if="list.length === 0" class="text-dim py-6 text-center text-xs">
                No announcement yet.
            </p>
            <div v-else class="space-y-3">
                <div v-for="a in list" :key="a.id" class="space-y-2">
                    <SettingsAnnouncementsEditor
                        v-if="editing?.id === a.id"
                        :announcement="a"
                        :saving="saving"
                        @submit="update"
                        @cancel="editing = null"
                    />
                    <template v-else>
                        <WhatsNewAnnouncement :announcement="a" />
                        <div v-if="a.can_edit" class="flex justify-end gap-2">
                            <button
                                type="button"
                                class="border-border text-dim hover:border-lava/30 hover:text-lava
                                    flex items-center gap-1 rounded-md border px-2 py-1 text-[11px]
                                    transition-all"
                                @click="editing = a"
                            >
                                <Icon name="heroicons:pencil-square" size="12" />
                                Edit
                            </button>
                            <button
                                type="button"
                                class="border-border text-dim hover:border-lava/30 hover:text-lava
                                    flex items-center gap-1 rounded-md border px-2 py-1 text-[11px]
                                    transition-all"
                                @click="deleting = a"
                            >
                                <Icon name="heroicons:trash" size="12" />
                                Delete
                            </button>
                        </div>
                    </template>
                </div>
            </div>
        </div>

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
