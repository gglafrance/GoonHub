<script setup lang="ts">
// Settings > Community > Webhooks (docs/WEBHOOKS.md): the Discord webhooks, their health and delivery log,
// test messages, and the editor (event picker by category, per-event filters, live embed
// preview). webhooks:view reads, webhooks:manage edits.
import type { Webhook, WebhookListResponse } from '~/types/webhooks';

const { fetchWebhooks, deleteWebhook, testWebhook } = useApiWebhooks();
const { message, error, clearMessages, setMessage, setError } = useSettingsMessage();

const state = ref<WebhookListResponse | null>(null);
const loading = ref(true);
const editing = ref<Webhook | null>(null);
const showEditor = ref(false);
const deleting = ref<Webhook | null>(null);
const testing = ref<number | null>(null);

const load = async (silent = false) => {
    if (!silent) loading.value = true;
    try {
        state.value = await fetchWebhooks();
    } catch (e: unknown) {
        setError(e, 'Failed to load the webhooks');
    } finally {
        loading.value = false;
    }
};

const openCreate = () => {
    editing.value = null;
    showEditor.value = true;
};
const openEdit = (w: Webhook) => {
    editing.value = w;
    showEditor.value = true;
};
const onSaved = (w: Webhook) => {
    showEditor.value = false;
    setMessage(`Webhook "${w.name}" saved`);
    load(true);
};

const runTest = async (w: Webhook) => {
    clearMessages();
    testing.value = w.id;
    try {
        const res = await testWebhook(w.id);
        if (res.ok) setMessage(`Test message sent to "${w.name}" (${res.duration_ms} ms)`);
        else setError(res.error || `Discord answered ${res.http_status ?? 'nothing'}`);
    } catch (e: unknown) {
        setError(e, 'Failed to send the test message');
    } finally {
        testing.value = null;
        load(true);
    }
};

const confirmDelete = async () => {
    const w = deleting.value;
    if (!w) return;
    clearMessages();
    try {
        await deleteWebhook(w.id);
        setMessage(`Webhook "${w.name}" deleted`);
    } catch (e: unknown) {
        setError(e, 'Failed to delete the webhook');
    } finally {
        deleting.value = null;
        load(true);
    }
};

const eventLabels = computed(() => {
    const map = new Map<string, string>();
    for (const e of state.value?.catalog.events ?? []) map.set(e.key, e.label);
    return map;
});
const atLimit = computed(
    () => !!state.value && state.value.webhooks.length >= state.value.max_webhooks,
);

onMounted(() => load());
</script>

<template>
    <div class="space-y-6">
        <SettingsNotice v-if="message" tone="success" :message="message" />
        <SettingsNotice v-if="error" tone="error" :message="error" />

        <SettingsNotice
            v-if="state && !state.enabled"
            tone="warning"
            message="Sending is turned off on this server (webhooks.enabled)."
        />
        <SettingsNotice
            v-else-if="state && !state.links_enabled"
            message="Messages carry no links: set webhooks.public_base_url to link them to GoonHub."
        />

        <SettingsSection
            title="Webhooks"
            description="Each one posts the events it picks to a Discord channel. Its URL is a secret, never shown again once saved."
        >
            <template v-if="state?.can_manage" #actions>
                <button
                    type="button"
                    :disabled="atLimit"
                    :title="atLimit ? `At most ${state.max_webhooks} webhooks` : undefined"
                    class="settings-button-primary"
                    @click="openCreate"
                >
                    <Icon name="heroicons:plus" size="15" />
                    Add webhook
                </button>
            </template>

            <div v-if="loading" class="flex justify-center py-8"><LoadingSpinner /></div>
            <p
                v-else-if="!state?.webhooks.length"
                class="text-dim px-5 py-8 text-center text-[13px]"
            >
                No webhook yet.
            </p>
            <template v-else>
                <SettingsWebhooksCard
                    v-for="w in state.webhooks"
                    :key="w.id"
                    :webhook="w"
                    :event-labels="eventLabels"
                    :can-manage="state.can_manage"
                    :testing="testing === w.id"
                    @edit="openEdit(w)"
                    @test="runTest(w)"
                    @delete="deleting = w"
                />
            </template>
        </SettingsSection>

        <SettingsWebhooksEditor
            v-if="state"
            :visible="showEditor"
            :webhook="editing"
            :catalog="state.catalog"
            :images-enabled="state.images_enabled"
            @close="showEditor = false"
            @saved="onSaved"
        />

        <UiConfirmModal
            :visible="!!deleting"
            title="Delete this webhook?"
            confirm-label="Delete"
            icon="heroicons:trash"
            @close="deleting = null"
            @confirm="confirmDelete"
        >
            <p>
                "{{ deleting?.name }}" stops receiving messages and its delivery log is deleted. The
                Discord webhook itself is not touched.
            </p>
        </UiConfirmModal>
    </div>
</template>
