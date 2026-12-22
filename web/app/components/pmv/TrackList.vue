<script setup lang="ts">
import type { PmvTrackItem } from '~/types/pmv';

// The musics of the user (docs/PMV.md): listen, rename, delete, and pick one when `selectable`.
const props = defineProps<{ selectable?: boolean }>();
const selected = defineModel<string>({ default: '' });
const tracks = defineModel<PmvTrackItem[]>('tracks', { required: true });

const pmv = usePmvStore();
const { updateTrack, deleteTrack, trackAudioUrl } = useApiPmv();

const listening = ref('');
const renaming = ref('');
const draft = ref('');
const deleting = ref<PmvTrackItem | null>(null);
const error = ref('');

const startRename = (t: PmvTrackItem) => {
    renaming.value = t.uuid;
    draft.value = t.name;
};
const rename = async (t: PmvTrackItem) => {
    const name = draft.value.trim();
    if (renaming.value !== t.uuid) return;
    renaming.value = '';
    if (!name || name === t.name) return;
    try {
        await updateTrack(t.uuid, { name });
        tracks.value = tracks.value.map((x) => (x.uuid === t.uuid ? { ...x, name } : x));
    } catch (e) {
        error.value = (e as Error).message;
    }
};
const remove = async () => {
    const t = deleting.value;
    deleting.value = null;
    if (!t) return;
    try {
        await deleteTrack(t.uuid);
        tracks.value = tracks.value.filter((x) => x.uuid !== t.uuid);
        if (selected.value === t.uuid) selected.value = '';
        void pmv.refresh();
    } catch (e) {
        error.value = (e as Error).message;
    }
};
const pick = (t: PmvTrackItem) => {
    if (props.selectable) selected.value = t.uuid;
};
const action = 'text-dim hover:text-lava rounded p-1 transition-colors disabled:opacity-30';
</script>

<template>
    <div class="space-y-2">
        <UiErrorAlert v-if="error" :message="error" />
        <ul class="border-border divide-border divide-y overflow-hidden rounded-xl border">
            <li
                v-for="t in tracks"
                :key="t.uuid"
                class="space-y-2 px-3 py-2"
                :class="selectable && selected === t.uuid ? 'bg-lava/10' : 'bg-surface'"
            >
                <div class="flex items-center gap-2">
                    <input
                        v-if="selectable"
                        type="radio"
                        name="pmv-track"
                        class="accent-lava"
                        :checked="selected === t.uuid"
                        :aria-label="t.name"
                        @change="pick(t)"
                    />
                    <form v-if="renaming === t.uuid" class="flex-1" @submit.prevent="rename(t)">
                        <input
                            v-model="draft"
                            maxlength="200"
                            class="border-border bg-void w-full rounded border px-2 py-1 text-sm
                                text-white focus:outline-none"
                            aria-label="Name of the music"
                            autofocus
                            @blur="rename(t)"
                            @keydown.esc="renaming = ''"
                        />
                    </form>
                    <button v-else type="button" class="min-w-0 flex-1 text-left" @click="pick(t)">
                        <span class="block truncate text-sm text-white">{{ t.name }}</span>
                        <span class="text-dim font-mono text-[11px]">
                            {{ formatPmvTime(t.duration) }}, {{ Math.round(t.bpm) }} BPM,
                            {{ formatPmvBytes(t.size_bytes) }}
                        </span>
                    </button>
                    <button
                        type="button"
                        :class="action"
                        :aria-label="listening === t.uuid ? 'Close the preview' : 'Listen'"
                        @click="listening = listening === t.uuid ? '' : t.uuid"
                    >
                        <Icon
                            :name="listening === t.uuid ? 'heroicons:x-mark' : 'heroicons:play'"
                            size="15"
                        />
                    </button>
                    <button
                        type="button"
                        :class="action"
                        aria-label="Rename"
                        @click="startRename(t)"
                    >
                        <Icon name="heroicons:pencil" size="15" />
                    </button>
                    <button
                        type="button"
                        :class="action"
                        :disabled="t.projects > 0"
                        :title="
                            t.projects > 0
                                ? `Used by ${t.projects} PMV${t.projects > 1 ? 's' : ''}`
                                : 'Delete'
                        "
                        aria-label="Delete"
                        @click="deleting = t"
                    >
                        <Icon name="heroicons:trash" size="15" />
                    </button>
                </div>
                <audio
                    v-if="listening === t.uuid"
                    :src="trackAudioUrl(t.uuid)"
                    controls
                    autoplay
                    class="h-9 w-full"
                />
            </li>
        </ul>
        <UiConfirmModal
            :visible="!!deleting"
            title="Delete this music?"
            confirm-label="Delete"
            icon="heroicons:trash"
            @close="deleting = null"
            @confirm="remove"
        >
            <p class="text-dim text-xs">{{ deleting?.name }} and its beats will be deleted.</p>
        </UiConfirmModal>
    </div>
</template>
