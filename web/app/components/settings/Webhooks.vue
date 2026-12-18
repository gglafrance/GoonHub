<script setup lang="ts">
// Settings > Webhooks (docs/WEBHOOKS.md): the Discord webhooks, their health and delivery log,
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

        <div class="glass-panel space-y-4 p-5">
            <div class="flex flex-wrap items-start justify-between gap-3">
                <div>
                    <h3 class="text-sm font-semibold text-white">Discord webhooks</h3>
                    <p class="text-dim mt-1 max-w-2xl text-[11px]">
                        Post events to Discord channels: new scenes, scans, failed jobs, automatic
                        deletions, sign-in failures, audit log actions... Each webhook picks its
                        events and filters. The webhook URL is a secret: it is never shown again
                        once saved.
                    </p>
                    <p v-if="state && !state.enabled" class="mt-1 text-[11px] text-amber-400">
                        Sending is turned off on this server (webhooks.enabled).
                    </p>
                    <p v-else-if="state && !state.links_enabled" class="text-dim mt-1 text-[11px]">
                        Messages carry no links: set webhooks.public_base_url to link them to
                        GoonHub.
                    </p>
                </div>
                <button
                    v-if="state?.can_manage"
                    :disabled="atLimit"
                    :title="atLimit ? `At most ${state.max_webhooks} webhooks` : undefined"
                    class="bg-lava hover:bg-lava-glow flex shrink-0 items-center gap-1.5 rounded-lg
                        px-3 py-1.5 text-[11px] font-semibold text-white transition-all
                        disabled:cursor-not-allowed disabled:opacity-40"
                    @click="openCreate"
                >
                    <Icon name="heroicons:plus" size="14" />
                    Add webhook
                </button>
            </div>

            <div v-if="loading" class="text-dim py-6 text-center text-xs">Loading...</div>
            <div v-else-if="!state?.webhooks.length" class="py-6 text-center">
                <Icon name="heroicons:bell-alert" size="32" class="text-dim/50 mx-auto mb-2" />
                <p class="text-dim text-xs">No webhook yet</p>
            </div>
            <div v-else class="space-y-2">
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
            </div>
        </div>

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
