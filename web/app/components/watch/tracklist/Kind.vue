<script setup lang="ts">
import type { SceneTracklist } from '~/composables/useSceneTracklist';
import { SCENE_TRACKLIST_KEY } from '~/composables/useSceneTracklist';
import type { Tracklist } from '~/types/tracklist';

// Editors settle what the matches alone can't: whether this video is made of the others
const props = defineProps<{ list: Tracklist }>();
const emit = defineEmits<{ report: [text: string, failed?: boolean] }>();
const tracklist = inject<SceneTracklist>(SCENE_TRACKLIST_KEY);

const choices = [
    { value: null, label: 'Automatic' },
    { value: true, label: 'Compilation' },
    { value: false, label: 'Not a compilation' },
];

const choose = async (value: boolean | null) => {
    if (value === props.list.is_compilation) return;
    try {
        await useApiTracklist().setCompilation(props.list.scene_id, value);
        await tracklist?.reload();
    } catch (e: unknown) {
        emit('report', e instanceof Error ? e.message : 'Failed to save', true);
    }
};
</script>

<template>
    <div class="border-border flex flex-wrap items-center gap-2 border-t pt-3">
        <span class="text-dim" title="Decides who is the original when the matches can't tell">
            This video is
        </span>
        <button
            v-for="choice in choices"
            :key="choice.label"
            class="rounded-lg border px-2 py-1 transition-colors"
            :class="
                list.is_compilation === choice.value
                    ? 'border-lava/50 bg-lava/10 text-white'
                    : 'border-border text-dim hover:text-white'
            "
            :aria-pressed="list.is_compilation === choice.value"
            @click="choose(choice.value)"
        >
            {{ choice.label }}
        </button>
    </div>
</template>
