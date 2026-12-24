<script setup lang="ts">
// Create or edit a webhook: name, URL (write-only), message look (mention, username,
// avatar), digest window, the events by category with their filters, and the live preview.
import type { Webhook, WebhookInput, WebhookListResponse } from '~/types/webhooks';

const props = defineProps<{
    visible: boolean;
    webhook: Webhook | null;
    catalog: WebhookListResponse['catalog'];
    imagesEnabled: boolean;
}>();

const emit = defineEmits<{ close: []; saved: [webhook: Webhook] }>();

const { createWebhook, updateWebhook } = useApiWebhooks();

const input = ref<WebhookInput>(emptyWebhookInput());
const saving = ref(false);
const error = ref('');
const creating = computed(() => props.webhook === null);
const problem = computed(() => webhookInputProblem(input.value, creating.value));

watch(
    () => props.visible,
    (visible) => {
        if (!visible) return;
        input.value = props.webhook ? webhookToInput(props.webhook) : emptyWebhookInput();
        error.value = '';
    },
    { immediate: true },
);

const save = async () => {
    if (problem.value) {
        error.value = problem.value;
        return;
    }
    saving.value = true;
    error.value = '';
    try {
        const saved = props.webhook
            ? await updateWebhook(props.webhook.id, input.value)
            : await createWebhook(input.value);
        emit('saved', saved);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to save the webhook';
    } finally {
        saving.value = false;
    }
};

const onKey = (e: KeyboardEvent) => {
    if (props.visible && e.key === 'Escape') emit('close');
};
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));

const labelClass = 'mb-1.5 block text-[13px] font-medium text-white';
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-x-0 top-0 bottom-[var(--app-bottom-nav-h)] z-50 flex items-start
                justify-center overflow-y-auto bg-black/70 p-0 backdrop-blur-sm sm:p-6"
            @click.self="emit('close')"
        >
            <div
                class="settings-page settings-panel w-full max-w-5xl p-4 sm:p-6"
                role="dialog"
                aria-modal="true"
                :aria-label="creating ? 'Add webhook' : 'Edit webhook'"
            >
                <div class="mb-4 flex items-center justify-between gap-3">
                    <h3 class="text-[15px] font-semibold text-white">
                        {{ creating ? 'Add webhook' : `Edit ${webhook?.name}` }}
                    </h3>
                    <button
                        class="text-dim rounded p-1 transition-colors hover:text-white"
                        aria-label="Close"
                        @click="emit('close')"
                    >
                        <Icon name="heroicons:x-mark" size="18" />
                    </button>
                </div>

                <div class="grid gap-5 lg:grid-cols-[minmax(0,1fr)_22rem]">
                    <form class="min-w-0 space-y-4" @submit.prevent="save">
                        <div class="grid gap-3 sm:grid-cols-2">
                            <label>
                                <span :class="labelClass">Name</span>
                                <input
                                    v-model="input.name"
                                    class="settings-input w-full"
                                    maxlength="100"
                                    placeholder="Admin channel"
                                />
                            </label>
                            <label class="flex items-end justify-between gap-3 pb-1">
                                <span class="text-[13px] text-white">
                                    Enabled
                                    <span class="text-dim block text-xs">
                                        Off: nothing is sent
                                    </span>
                                </span>
                                <UiToggle v-model="input.enabled" />
                            </label>
                            <label class="sm:col-span-2">
                                <span :class="labelClass">Discord webhook URL</span>
                                <input
                                    v-model="input.url"
                                    class="settings-input w-full font-mono"
                                    type="password"
                                    autocomplete="off"
                                    :placeholder="
                                        creating
                                            ? 'https://discord.com/api/webhooks/...'
                                            : `${webhook?.url_masked} (leave empty to keep it)`
                                    "
                                />
                                <span class="text-dim mt-1 block text-xs">
                                    In Discord: channel settings > Integrations > Webhooks > Copy
                                    Webhook URL. Never shown again once saved.
                                </span>
                            </label>
                            <label>
                                <span :class="labelClass">Mention</span>
                                <input
                                    v-model="input.mention"
                                    class="settings-input w-full"
                                    placeholder="role:123..., user:123..., @here"
                                />
                            </label>
                            <label>
                                <span :class="labelClass">Digest window, in minutes</span>
                                <input
                                    v-model.number="input.digest_minutes"
                                    class="settings-input w-full"
                                    type="number"
                                    min="1"
                                    max="1440"
                                />
                            </label>
                            <label>
                                <span :class="labelClass">Bot name</span>
                                <input
                                    v-model="input.username"
                                    class="settings-input w-full"
                                    maxlength="80"
                                    placeholder="Webhook default"
                                />
                            </label>
                            <label>
                                <span :class="labelClass">Avatar URL</span>
                                <input
                                    v-model="input.avatar_url"
                                    class="settings-input w-full"
                                    placeholder="https://..."
                                />
                            </label>
                            <SettingsWebhooksImageModeField
                                v-model="input.image_mode"
                                :images-enabled="imagesEnabled"
                                class="sm:col-span-2"
                            />
                        </div>

                        <SettingsWebhooksEventPicker
                            :model-value="input"
                            :catalog="catalog"
                            @update:model-value="(v: WebhookInput) => (input = v)"
                        />

                        <SettingsNotice v-if="error" tone="error" :message="error" />
                        <div class="flex justify-end gap-2">
                            <button type="button" class="settings-button" @click="emit('close')">
                                Cancel
                            </button>
                            <button
                                type="submit"
                                :disabled="saving"
                                :title="problem || undefined"
                                class="settings-button-primary"
                            >
                                {{ saving ? 'Saving...' : 'Save' }}
                            </button>
                        </div>
                    </form>

                    <SettingsWebhooksEmbedPreview
                        :input="input"
                        :events="catalog.events"
                        class="lg:sticky lg:top-0 lg:self-start"
                    />
                </div>
            </div>
        </div>
    </Teleport>
</template>
