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

const inputClass = `border-border bg-void/80 placeholder-dim/50 focus:border-lava/40
    focus:ring-lava/20 w-full rounded-lg border px-3 py-2 text-xs text-white transition-all
    focus:ring-1 focus:outline-none`;
const labelClass = 'text-dim mb-1 block text-[10px] font-medium tracking-wider uppercase';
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
                class="glass-panel border-border w-full max-w-5xl border p-4 sm:p-6"
                role="dialog"
                aria-modal="true"
                :aria-label="creating ? 'Add webhook' : 'Edit webhook'"
            >
                <div class="mb-4 flex items-center justify-between gap-3">
                    <h3 class="text-sm font-semibold text-white">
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
                                    :class="inputClass"
                                    maxlength="100"
                                    placeholder="Admin channel"
                                />
                            </label>
                            <label class="flex items-end justify-between gap-3 pb-1">
                                <span class="text-xs text-white">
                                    Enabled
                                    <span class="text-dim block text-[10px]">
                                        Off: nothing is sent
                                    </span>
                                </span>
                                <UiToggle v-model="input.enabled" />
                            </label>
                            <label class="sm:col-span-2">
                                <span :class="labelClass">Discord webhook URL</span>
                                <input
                                    v-model="input.url"
                                    :class="inputClass"
                                    class="font-mono"
                                    type="password"
                                    autocomplete="off"
                                    :placeholder="
                                        creating
                                            ? 'https://discord.com/api/webhooks/...'
                                            : `${webhook?.url_masked} (leave empty to keep it)`
                                    "
                                />
                                <span class="text-dim mt-1 block text-[10px]">
                                    Channel settings > Integrations > Webhooks > Copy Webhook URL.
                                    Stored on the server, never shown again.
                                </span>
                            </label>
                            <label>
                                <span :class="labelClass">Mention</span>
                                <input
                                    v-model="input.mention"
                                    :class="inputClass"
                                    placeholder="role:123..., user:123..., @here"
                                />
                            </label>
                            <label>
                                <span :class="labelClass">Digest window (minutes)</span>
                                <input
                                    v-model.number="input.digest_minutes"
                                    :class="inputClass"
                                    type="number"
                                    min="1"
                                    max="1440"
                                />
                            </label>
                            <label>
                                <span :class="labelClass">Bot name</span>
                                <input
                                    v-model="input.username"
                                    :class="inputClass"
                                    maxlength="80"
                                    placeholder="Webhook default"
                                />
                            </label>
                            <label>
                                <span :class="labelClass">Avatar URL</span>
                                <input
                                    v-model="input.avatar_url"
                                    :class="inputClass"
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

                        <div
                            v-if="error"
                            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2
                                text-xs"
                        >
                            {{ error }}
                        </div>
                        <div class="flex justify-end gap-2">
                            <button
                                type="button"
                                class="border-border rounded-lg border px-3 py-1.5 text-xs
                                    text-white transition-colors hover:bg-white/5"
                                @click="emit('close')"
                            >
                                Cancel
                            </button>
                            <button
                                type="submit"
                                :disabled="saving"
                                :title="problem || undefined"
                                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                                    font-semibold text-white transition-all disabled:opacity-40"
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
