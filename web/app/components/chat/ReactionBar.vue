<script setup lang="ts">
// One-click live reactions, plus the full picker (emoji and server emotes). Shared by the
// Goon2gether room and the TV. An emote that no longer exists is left out.
const props = withDefaults(defineProps<{ emojis: readonly string[]; up?: boolean }>(), {
    up: false,
});
const emit = defineEmits<{ react: [key: string] }>();

const { byName, load } = useTogetherEmotes();
onMounted(() => load());
const shown = computed(() =>
    props.emojis.filter(
        (e) => !isCustomEmoteReaction(e) || byName.value.has(e.slice(1, -1).toLowerCase()),
    ),
);

const showPicker = ref(false);
const root = ref<HTMLElement | null>(null);

const pick = (value: string) => {
    emit('react', value);
    showPicker.value = false;
};

const onDocumentClick = (e: MouseEvent) => {
    if (showPicker.value && root.value && !root.value.contains(e.target as Node)) {
        showPicker.value = false;
    }
};
onMounted(() => document.addEventListener('click', onDocumentClick));
onBeforeUnmount(() => document.removeEventListener('click', onDocumentClick));
</script>

<template>
    <div ref="root" class="relative flex flex-wrap items-center gap-1">
        <span class="text-dim mr-1 text-[10px] font-medium tracking-wider uppercase">React</span>
        <button
            v-for="e in shown"
            :key="e"
            type="button"
            class="border-border bg-panel hover:border-lava/30 flex h-7 w-7 items-center
                justify-center rounded-md border text-base transition-all hover:-translate-y-px"
            :title="`React with ${e}`"
            @click="emit('react', e)"
        >
            <ChatReactionEmote :value="e" />
        </button>
        <button
            type="button"
            class="border-border bg-panel text-dim hover:border-lava/30 hover:text-lava flex h-7 w-7
                items-center justify-center rounded-md border transition-all"
            title="More reactions"
            @click.stop="showPicker = !showPicker"
        >
            <Icon name="heroicons:face-smile" size="14" />
        </button>
        <div
            v-if="showPicker"
            class="absolute left-0 z-30"
            :class="up ? 'bottom-full mb-2' : 'top-full mt-2'"
        >
            <TogetherChatEmojiPicker @pick="pick" @close="showPicker = false" />
        </div>
    </div>
</template>
