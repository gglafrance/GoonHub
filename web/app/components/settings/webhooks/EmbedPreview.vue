<script setup lang="ts">
// Live preview of a webhook's messages: the server formats a sample event of the chosen type
// with the webhook's mention, name and avatar, rendered like a Discord embed.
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
    () => [eventType.value, props.input.mention, props.input.username, props.input.avatar_url],
    refresh,
    { immediate: true },
);
onBeforeUnmount(() => clearTimeout(timer));

const embed = computed(() => payload.value?.embeds[0]);
// External images may be refused (CSP, dead link): the default avatar or nothing instead
const avatarFailed = ref(false);
const thumbFailed = ref(false);
watch(
    () => [payload.value?.avatar_url, embed.value?.thumbnail?.url],
    () => {
        avatarFailed.value = false;
        thumbFailed.value = false;
    },
);
const lines = computed(() => (embed.value?.description ?? '').split('\n'));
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
        <div v-if="payload && embed" class="rounded-lg bg-[#313338] p-3 text-[13px] leading-snug">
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
                    <div
                        class="mt-1 rounded border-l-4 bg-[#2b2d31] p-3"
                        :style="{ borderColor: discordColorHex(embed.color) }"
                    >
                        <div class="flex gap-3">
                            <div class="min-w-0 flex-1 space-y-1">
                                <p class="font-semibold break-words">
                                    <a
                                        v-if="embed.url"
                                        :href="embed.url"
                                        target="_blank"
                                        rel="noopener noreferrer"
                                        class="text-[#00a8fc] hover:underline"
                                    >
                                        {{ embed.title }}
                                    </a>
                                    <span v-else class="text-white">{{ embed.title }}</span>
                                </p>
                                <div
                                    v-if="embed.description"
                                    class="text-[12px] break-words text-[#dbdee1]"
                                >
                                    <p v-for="(line, i) in lines" :key="i" class="min-h-[1em]">
                                        <template
                                            v-for="(seg, j) in discordSegments(line)"
                                            :key="j"
                                        >
                                            <a
                                                v-if="seg.href"
                                                :href="seg.href"
                                                target="_blank"
                                                rel="noopener noreferrer"
                                                class="text-[#00a8fc] hover:underline"
                                                >{{ seg.text }}</a
                                            >
                                            <template v-else>{{ seg.text }}</template>
                                        </template>
                                    </p>
                                </div>
                                <div
                                    v-if="embed.fields?.length"
                                    class="grid grid-cols-3 gap-x-3 gap-y-1.5 pt-1"
                                >
                                    <div
                                        v-for="(f, i) in embed.fields"
                                        :key="i"
                                        :class="f.inline ? '' : 'col-span-3'"
                                    >
                                        <div class="text-[11px] font-semibold text-white">
                                            {{ f.name }}
                                        </div>
                                        <div class="text-[11px] break-words text-[#dbdee1]">
                                            {{ unescapeDiscord(f.value).replace(/`/g, '') }}
                                        </div>
                                    </div>
                                </div>
                                <p v-if="embed.footer" class="pt-1 text-[10px] text-[#949ba4]">
                                    {{ embed.footer.text }}
                                    <template v-if="embed.timestamp">
                                        · <UiFormattedDate :datetime="embed.timestamp" time />
                                    </template>
                                </p>
                            </div>
                            <img
                                v-if="embed.thumbnail && !thumbFailed"
                                :src="embed.thumbnail.url"
                                alt=""
                                class="h-16 w-16 shrink-0 rounded object-cover"
                                @error="thumbFailed = true"
                            />
                        </div>
                    </div>
                </div>
            </div>
        </div>
        <p class="text-dim text-[10px]">
            Sample data. Digest events gather what happens over the window into one message.
        </p>
    </div>
</template>
