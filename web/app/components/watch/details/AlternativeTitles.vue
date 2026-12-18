<script setup lang="ts">
import type { SceneAlternativeTitle } from '~/types/scene';

// Dropdown of the alternative titles of a scene: the names of the files of its deleted copies,
// kept so that what a file name told (performer, studio, title) is never lost. File names are
// file information: shown only with files:view_paths (the API refuses the request otherwise).
// Renders nothing when the scene has none.
const props = defineProps<{
    sceneId: number;
}>();

const { fetchSceneAlternativeTitles } = useApiScenes();
const perms = useMyPermissions();
const { copied, copy } = useClipboard(1500);

const titles = ref<SceneAlternativeTitle[]>([]);
const open = ref(false);
const copiedId = ref<number | null>(null);
const rootRef = ref<HTMLElement | null>(null);

const load = async () => {
    const id = props.sceneId;
    if (!perms.has('files:view_paths')) return;
    try {
        const res = await fetchSceneAlternativeTitles(id);
        if (id === props.sceneId) titles.value = res.alternative_titles ?? [];
    } catch {
        // Informational only: hide the dropdown on error
        if (id === props.sceneId) titles.value = [];
    }
};

const copyTitle = async (t: SceneAlternativeTitle) => {
    if (await copy(t.title)) copiedId.value = t.id;
};

const onPointerDown = (e: MouseEvent) => {
    if (rootRef.value && !rootRef.value.contains(e.target as Node)) open.value = false;
};
const onKeydown = (e: KeyboardEvent) => {
    if (e.key === 'Escape') open.value = false;
};

watch(open, (isOpen) => {
    if (isOpen) {
        document.addEventListener('mousedown', onPointerDown);
        document.addEventListener('keydown', onKeydown);
    } else {
        document.removeEventListener('mousedown', onPointerDown);
        document.removeEventListener('keydown', onKeydown);
    }
});

onBeforeUnmount(() => {
    document.removeEventListener('mousedown', onPointerDown);
    document.removeEventListener('keydown', onKeydown);
});

watch(
    () => props.sceneId,
    () => {
        open.value = false;
        titles.value = [];
        load();
    },
    { immediate: true },
);

defineExpose({ reload: load });
</script>

<template>
    <div v-if="titles.length > 0" ref="rootRef" class="relative">
        <button
            type="button"
            class="border-border/60 text-dim inline-flex items-center gap-1.5 rounded-full border
                bg-white/3 px-2.5 py-1 text-[11px] transition-colors hover:border-white/20
                hover:text-white"
            :class="{ 'border-lava/40 text-white': open }"
            :aria-expanded="open"
            aria-haspopup="listbox"
            title="Names of the deleted copies of this scene"
            @click="open = !open"
        >
            <Icon name="heroicons:document-duplicate" size="12" />
            <span>Alternative titles ({{ titles.length }})</span>
            <Icon
                name="heroicons:chevron-down"
                size="12"
                class="transition-transform"
                :class="{ 'rotate-180': open }"
            />
        </button>

        <div
            v-if="open"
            class="border-border bg-panel/95 absolute top-full left-0 z-30 mt-1.5 w-full max-w-xl
                overflow-hidden rounded-lg border shadow-xl shadow-black/40 backdrop-blur-md"
        >
            <ul class="max-h-72 overflow-y-auto py-1" role="listbox">
                <li
                    v-for="t in titles"
                    :key="t.id"
                    class="group flex items-start gap-2 px-3 py-1.5 hover:bg-white/5"
                    role="option"
                    :aria-selected="false"
                >
                    <div class="min-w-0 flex-1">
                        <p class="text-[12px] leading-snug break-words text-white/90">
                            {{ t.title }}
                        </p>
                        <p class="text-dim/60 text-[10px]">
                            Copy deleted <UiFormattedDate :datetime="t.created_at" />
                        </p>
                    </div>
                    <button
                        type="button"
                        class="text-dim mt-0.5 shrink-0 rounded p-0.5 opacity-0 transition
                            group-hover:opacity-100 hover:text-white focus:opacity-100"
                        :title="copied && copiedId === t.id ? 'Copied' : 'Copy'"
                        @click="copyTitle(t)"
                    >
                        <Icon
                            :name="
                                copied && copiedId === t.id
                                    ? 'heroicons:check'
                                    : 'heroicons:clipboard-document'
                            "
                            size="13"
                            :class="{ 'text-emerald-400': copied && copiedId === t.id }"
                        />
                    </button>
                </li>
            </ul>
        </div>
    </div>
</template>
