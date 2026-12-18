<script setup lang="ts">
// Links one torrent file to a scene by hand (torrents:link): a scene picked in the library
// (search picker, scenes:view) or typed by id. Only the link is recorded: no file is touched.
import type { TorrentLibraryFile } from '~/types/torrentLink';
import type { PickedItem } from '~/utils/picker';

const props = defineProps<{
    visible: boolean;
    torrentId: number;
    file: TorrentLibraryFile | null;
}>();

const emit = defineEmits<{ close: []; linked: [] }>();

const api = useApiTorrentLink();
const canSearch = computed(() => hasMyPermission('scenes:view'));

const sceneId = ref<number | null>(null);
const sceneTitle = ref('');
const pickerOpen = ref(false);
const busy = ref(false);
const error = ref('');

watch(
    () => props.visible,
    (v) => {
        if (!v) return;
        sceneId.value = props.file?.scene_id ?? null;
        sceneTitle.value = props.file?.scene_title ?? '';
        error.value = '';
        pickerOpen.value = false;
    },
);

function onPicked(items: PickedItem[]) {
    pickerOpen.value = false;
    const first = items[0];
    if (first?.kind !== 'scene') return;
    sceneId.value = first.scene.id;
    sceneTitle.value = first.scene.title;
}

function onTyped() {
    sceneTitle.value = '';
}

const valid = computed(
    () => sceneId.value !== null && Number.isInteger(sceneId.value) && sceneId.value > 0,
);

async function link() {
    if (!props.file || !valid.value) return;
    busy.value = true;
    error.value = '';
    try {
        await api.linkFile(props.torrentId, props.file.index, sceneId.value!);
        emit('linked');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to link the file';
    } finally {
        busy.value = false;
    }
}

function onKey(e: KeyboardEvent) {
    if (props.visible && !pickerOpen.value && e.key === 'Escape') emit('close');
}
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible && file && !pickerOpen"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <div class="glass-panel border-border w-full max-w-md border p-5">
                <h3 class="mb-1 text-sm font-semibold text-white">Link to a scene</h3>
                <p class="text-dim mb-3 text-xs break-all">{{ file.path }}</p>
                <div class="flex flex-wrap items-end gap-2">
                    <label class="text-dim flex-1 text-[11px]">
                        Scene id
                        <input
                            v-model.number="sceneId"
                            type="number"
                            min="1"
                            inputmode="numeric"
                            class="border-border bg-surface focus:border-lava/40 mt-0.5 w-full
                                rounded-md border px-2 py-1 text-xs text-white outline-none"
                            @input="onTyped"
                            @keydown.enter="link"
                        />
                    </label>
                    <button
                        v-if="canSearch"
                        type="button"
                        class="border-border text-muted hover:border-lava/30 flex items-center gap-1
                            rounded-md border px-2 py-1 text-[11px] hover:text-white"
                        @click="pickerOpen = true"
                    >
                        <Icon name="heroicons:magnifying-glass" size="12" />
                        Search the library
                    </button>
                </div>
                <p v-if="sceneTitle" class="mt-2 truncate text-xs text-white">
                    {{ sceneTitle }}
                </p>
                <p class="text-dim mt-3 text-[11px]">
                    Only the link is recorded: no file is moved, renamed or verified. Use "Verify"
                    afterwards to compare the pieces.
                </p>
                <p v-if="error" class="text-lava mt-2 text-xs">{{ error }}</p>
                <div class="mt-4 flex justify-end gap-2">
                    <button
                        type="button"
                        class="text-dim rounded-lg px-3 py-1.5 text-xs hover:text-white"
                        :disabled="busy"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        type="button"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                            font-semibold text-white disabled:cursor-not-allowed
                            disabled:opacity-40"
                        :disabled="busy || !valid"
                        @click="link"
                    >
                        {{ busy ? 'Linking...' : 'Link' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
    <PickerModal
        v-if="canSearch && visible"
        :visible="pickerOpen"
        :tabs="['scenes']"
        title="Pick the scene of this file"
        confirm-label="Use this scene"
        @picked="onPicked"
        @close="pickerOpen = false"
    />
</template>
