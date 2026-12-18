<script setup lang="ts">
// Live preview of a webhook's messages: the server formats a sample event of the chosen type
// with the webhook's mention, name, avatar and image mode, rendered like Discord embeds.
import type { DiscordPayload, WebhookEventType, WebhookInput } from '~/types/webhooks';

const props = defineProps<{
    input: WebhookInput;
    events: WebhookEventType[];
}>();

const { previewWebhook } = useApiWebhooks();

const chosen = ref('');
const payload = ref<DiscordPayload | null>(null);
const error = ref('');

// The previewed type: the one picked, else the first selected event, else the first one
const eventType = computed(() => {
    if (chosen.value && props.events.some((e) => e.key === chosen.value)) return chosen.value;
    return props.input.events[0] ?? props.events[0]?.key ?? '';
});
const options = computed(() =>
    props.input.events.length
        ? props.events.filter((e) => props.input.events.includes(e.key))
        : props.events,
);

let timer: ReturnType<typeof setTimeout> | undefined;
let seq = 0;
const refresh = () => {
    clearTimeout(timer);
    timer = setTimeout(async () => {
        if (!eventType.value) return;
        const mine = ++seq;
        try {
            const p = await previewWebhook({
                event_type: eventType.value,
                mention: props.input.mention,
                username: props.input.username,
                avatar_url: props.input.avatar_url,
                image_mode: props.input.image_mode,
            });
            if (mine !== seq) return;
            payload.value = p;
            error.value = '';
        } catch (e: unknown) {
            if (mine === seq) error.value = e instanceof Error ? e.message : 'Preview failed';
        }
    }, 250);
};
watch(
    () => [
        eventType.value,
        props.input.mention,
        props.input.username,
        props.input.avatar_url,
        props.input.image_mode,
    ],
    refresh,
    { immediate: true },
);
onBeforeUnmount(() => clearTimeout(timer));

// External avatars may be refused (CSP, dead link): the default avatar instead
const avatarFailed = ref(false);
watch(
    () => payload.value?.avatar_url,
    () => {
        avatarFailed.value = false;
    },
);
</script>

<template>
    <div class="space-y-2">
        <div class="flex items-center justify-between gap-2">
            <span class="text-dim text-[10px] font-medium tracking-wider uppercase">Preview</span>
            <select
                :value="eventType"
                class="border-border bg-void/80 min-w-0 rounded-md border px-2 py-1 text-[11px]
                    text-white"
                aria-label="Previewed event"
                @change="chosen = ($event.target as HTMLSelectElement).value"
            >
                <option v-for="e in options" :key="e.key" :value="e.key">{{ e.label }}</option>
            </select>
        </div>

        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>

        <!-- Discord look: its own dark grey, not the app's palette -->
        <div
            v-if="payload?.embeds.length"
            class="rounded-lg bg-[#313338] p-3 text-[13px] leading-snug"
        >
            <div class="flex gap-3">
                <img
                    v-if="payload.avatar_url && !avatarFailed"
                    :src="payload.avatar_url"
                    alt=""
                    class="h-9 w-9 shrink-0 rounded-full object-cover"
                    referrerpolicy="no-referrer"
                    @error="avatarFailed = true"
                />
                <div
                    v-else
                    class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full
                        bg-[#5865f2]"
                >
                    <Icon name="heroicons:bell" size="18" class="text-white" />
                </div>
                <div class="min-w-0 flex-1">
                    <div class="flex items-center gap-1.5">
                        <span class="font-medium text-white">
                            {{ payload.username || 'Webhook' }}
                        </span>
                        <span class="rounded bg-[#5865f2] px-1 text-[9px] font-semibold text-white">
                            APP
                        </span>
                    </div>
                    <p v-if="payload.content" class="mt-0.5">
                        <span class="rounded bg-[#5865f2]/30 px-0.5 text-[#c9cdfb]">
                            {{ payload.content }}
                        </span>
                    </p>
                    <div class="mt-1 space-y-1">
                        <SettingsWebhooksEmbedCard
                            v-for="(e, i) in payload.embeds"
                            :key="i"
                            :embed="e"
                        />
                    </div>
                </div>
            </div>
        </div>
        <p class="text-dim text-[10px]">
            Sample data. Digest events gather what happens over the window into one message.
        </p>
    </div>
</template>
