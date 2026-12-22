<script setup lang="ts">
import type { MessagePolicy, MessageSettings } from '~/types/messages';

// Rows of the message settings: who may write to me, and the notices of incoming messages.
const api = useApiMessages();
const messagesStore = useMessagesStore();
const settings = ref<MessageSettings | null>(null);
const policy = ref<MessagePolicy>('friends' as MessagePolicy);
const toasts = ref(true);
const error = ref('');

const options = computed(() =>
    (settings.value?.policies ?? []).map((p) => ({ value: p.value, label: p.label })),
);
const description = computed(
    () => settings.value?.policies.find((p) => p.value === policy.value)?.description ?? '',
);

function adopt(value: MessageSettings) {
    settings.value = value;
    policy.value = value.policy;
    toasts.value = value.toasts;
}
onMounted(async () => {
    try {
        adopt(await api.getSettings());
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'The message settings could not be loaded';
    }
});

useSettingsForm({
    dirty: () =>
        !!settings.value &&
        (policy.value !== settings.value.policy || toasts.value !== settings.value.toasts),
    save: async () => {
        const update: { policy?: MessagePolicy; toasts?: boolean } = {};
        if (policy.value !== settings.value?.policy) update.policy = policy.value;
        if (toasts.value !== settings.value?.toasts) update.toasts = toasts.value;
        adopt(await api.updateSettings(update));
        messagesStore.settings = settings.value;
    },
    discard: () => settings.value && adopt(settings.value),
});
</script>

<template>
    <div v-if="error" class="p-3"><SettingsNotice tone="error" :message="error" /></div>
    <template v-else-if="settings">
        <SettingsSelect
            v-model="policy"
            label="Who can message me"
            :hint="`${description} Conversations already open stay readable.`"
            :options="options"
        />
        <SettingsSwitch
            v-model="toasts"
            label="Notices for new messages"
            hint="Shown outside the Messages page, never for a muted conversation."
        />
    </template>
</template>
