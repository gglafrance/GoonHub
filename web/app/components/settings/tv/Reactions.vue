<script setup lang="ts">
import type ReactionPicker from '~/components/chat/ReactionPicker.vue';

// The quick reactions of the TV: emoji and emotes of the server, in the order they are added.
const model = defineModel<string[]>({ required: true });
defineProps<{ disabled?: boolean }>();

const MAX = 24;
const picker = ref<InstanceType<typeof ReactionPicker> | null>(null);

const add = (key: string) => {
    if (!model.value.includes(key) && model.value.length < MAX) model.value = [...model.value, key];
};
const remove = (key: string) => (model.value = model.value.filter((k) => k !== key));
</script>

<template>
    <SettingsRow
        label="Quick reactions"
        :hint="`One click away under the video, ${model.length} of ${MAX}. Click one to remove it.`"
        stack
        :disabled="disabled"
    >
        <div class="flex flex-wrap gap-1.5">
            <button
                v-for="key in model"
                :key="key"
                type="button"
                class="border-border hover:border-lava/50 flex h-9 min-w-9 items-center
                    justify-center rounded-lg border bg-white/3 px-1.5 text-lg"
                :title="`Remove ${key}`"
                :aria-label="`Remove ${key}`"
                @click="remove(key)"
            >
                <ChatReactionEmote :value="key" />
            </button>
            <button
                v-if="model.length < MAX"
                type="button"
                class="border-border-hover text-muted flex h-9 w-9 items-center justify-center
                    rounded-lg border border-dashed hover:text-white"
                title="Add a reaction"
                aria-label="Add a reaction"
                @click="picker?.toggle($event.currentTarget as HTMLElement)"
            >
                <Icon name="heroicons:plus" size="16" />
            </button>
        </div>
        <ChatReactionPicker ref="picker" @pick="add" />
    </SettingsRow>
</template>
