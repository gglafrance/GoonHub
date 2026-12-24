<script setup lang="ts">
import type TogetherChatInput from '~/components/together/chat/Input.vue';
import type { useTvLive } from '~/composables/useTvLive';
import type { TvChatMessage } from '~/types/tv';
import type { ReactionLimits } from '~/utils/reactions';

// Chat of the TV channel watched (docs/TV_CHANNELS.md): the last messages, new ones as they
// come, reactions on them. Same line and input as the chat of Goon2gether.
const props = defineProps<{
    live: ReturnType<typeof useTvLive>;
    channelName: string;
    viewers: number | null;
    closable: boolean;
}>();
const emit = defineEmits<{ close: [] }>();

const tv = useTvStore();
const auth = useAuthStore();
const presence = usePresenceStore();
const { messages, loaded, error, canWrite, canReact, canModerate } = props.live;

const myId = computed(() => auth.user?.id ?? 0);
const limits = computed<ReactionLimits>(() => ({
    maxKinds: tv.status?.chat_reaction_limits.max_kinds ?? 0,
    maxPerUser: tv.status?.chat_reaction_limits.max_per_user ?? 0,
}));
const isMine = (m: TvChatMessage) => m.user.id === myId.value;

const list = ref<HTMLElement | null>(null);
const input = ref<InstanceType<typeof TogetherChatInput> | null>(null);
// Follows the new messages only while at the bottom
let stick = true;
const toBottom = () => {
    if (list.value) list.value.scrollTop = list.value.scrollHeight;
};
const onScroll = () => {
    const el = list.value;
    // Hidden (another tab of a small screen): as it was
    if (el && el.clientHeight > 0) stick = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
};
watch(messages, async () => {
    if (!stick) return;
    await nextTick();
    toBottom();
});
watch(
    () => props.channelName,
    () => (stick = true),
);
// Shown again, or another height
let observer: ResizeObserver | null = null;
onMounted(() => {
    observer = new ResizeObserver(() => stick && toBottom());
    if (list.value) observer.observe(list.value);
});
onBeforeUnmount(() => observer?.disconnect());

const send = async (text: string) => {
    stick = true;
    if (!(await props.live.send(text))) input.value?.restore(text);
};
</script>

<template>
    <section
        aria-label="Chat"
        class="border-border bg-surface flex min-h-0 flex-1 flex-col rounded-xl border"
    >
        <div class="border-border flex items-center gap-2 border-b px-3 py-2">
            <Icon name="heroicons:chat-bubble-left-right" size="13" class="text-lava shrink-0" />
            <h2 class="min-w-0 truncate text-xs font-semibold text-white">{{ channelName }}</h2>
            <span
                v-if="viewers !== null"
                class="text-dim ml-auto flex shrink-0 items-center gap-1 text-[11px] tabular-nums"
                :title="`${viewers} watching`"
            >
                <Icon name="heroicons:eye" size="12" />
                {{ viewers }}
            </span>
            <button
                v-if="closable"
                type="button"
                class="text-dim shrink-0 hover:text-white"
                :class="{ 'ml-auto': viewers === null }"
                title="Hide the chat (C)"
                aria-label="Hide the chat"
                @click="emit('close')"
            >
                <Icon name="heroicons:x-mark" size="15" />
            </button>
        </div>
        <div
            ref="list"
            class="min-h-0 flex-1 space-y-0.5 overflow-y-auto overscroll-contain px-1 py-2"
            @scroll.passive="onScroll"
        >
            <p v-if="loaded && !messages.length" class="text-dim py-6 text-center text-[11px]">
                No message yet. Say hi!
            </p>
            <TogetherChatMessage
                v-for="m in messages"
                :key="m.id"
                :message="tvChatLine(m)"
                :mine="isMine(m)"
                :can-delete="isMine(m) || canModerate"
                :pills="messageReactionPills(m.reactions, myId)"
                :can-react="canReact"
                can-unreact
                :reaction-limits="limits"
                @delete="live.remove(m, isMine(m))"
                @react="live.reactTo"
            >
                <template #avatar>
                    <SocialUserAvatar
                        size="xs"
                        :username="m.user.username"
                        :display-name="m.user.display_name"
                        :user-id="m.user.id"
                        :avatar-version="m.user.avatar_version"
                    />
                </template>
            </TogetherChatMessage>
        </div>
        <div class="border-border space-y-1.5 border-t p-2">
            <p v-if="error" role="alert" class="text-lava px-1 text-[11px]">{{ error }}</p>
            <p
                v-if="presence.invisible && (canWrite || canReact)"
                class="text-dim px-1 text-[11px]"
            >
                You are invisible and not counted, but your name shows on what you write here and on
                your reactions to messages.
            </p>
            <TogetherChatInput
                v-if="canWrite"
                ref="input"
                :max-length="tv.status?.chat_max_length ?? 500"
                @send="send"
            />
            <p v-else class="text-dim px-1 py-1 text-[11px]">You can read this chat only.</p>
        </div>
    </section>
</template>
