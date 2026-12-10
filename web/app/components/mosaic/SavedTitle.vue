<script setup lang="ts">
import type { MosaicSyncStatus } from '~/composables/useMosaicServerSync';

// Title of a saved mosaic in the toolbar (docs/MOSAIC.md): back to the hub, the name (click to
// rename) and the save state (Saving, Saved, an error with Try again, "Updated" for a moment
// after a change made in another tab or device).
const props = defineProps<{
    name: string;
    status: MosaicSyncStatus;
    error: string;
    /** Increases on every change made elsewhere */
    changedElsewhere: number;
}>();

const emit = defineEmits<{
    rename: [name: string];
    retry: [];
}>();

const editing = ref(false);
const draft = ref('');
const input = ref<HTMLInputElement | null>(null);
const updated = ref(false);
let updatedTimer: ReturnType<typeof setTimeout> | null = null;

watch(
    () => props.changedElsewhere,
    () => {
        updated.value = true;
        if (updatedTimer) clearTimeout(updatedTimer);
        updatedTimer = setTimeout(() => (updated.value = false), 2500);
    },
);
onBeforeUnmount(() => {
    if (updatedTimer) clearTimeout(updatedTimer);
});

const startEdit = async () => {
    draft.value = props.name;
    editing.value = true;
    await nextTick();
    input.value?.select();
};

const confirm = () => {
    if (!editing.value) return;
    editing.value = false;
    const n = draft.value.trim();
    if (n && n !== props.name) emit('rename', n);
};
</script>

<template>
    <NuxtLink
        :to="MOSAIC_HUB_PATH"
        class="text-dim hover:text-lava shrink-0 transition-colors"
        title="All mosaics"
        aria-label="All mosaics"
    >
        <Icon name="heroicons:arrow-left" size="14" />
    </NuxtLink>
    <input
        v-if="editing"
        ref="input"
        v-model="draft"
        maxlength="100"
        class="border-lava/40 bg-void w-40 rounded-md border px-2 py-0.5 text-sm text-white
            outline-none sm:w-56"
        aria-label="Name of the mosaic"
        @keydown.enter.prevent="confirm"
        @keydown.esc.prevent="editing = false"
        @blur="confirm"
    />
    <h1
        v-else
        class="hover:text-lava max-w-[40vw] cursor-text truncate text-sm font-semibold text-white
            sm:max-w-xs"
        :title="`${name} (click to rename)`"
        @click="startEdit"
    >
        {{ name || 'Mosaic' }}
    </h1>
    <span v-if="status === 'error'" class="text-lava flex items-center gap-1 text-[11px]">
        <Icon name="heroicons:exclamation-triangle" size="12" />
        <span class="hidden sm:inline">{{ error || 'Not saved' }}</span>
        <button type="button" class="underline hover:text-white" @click="emit('retry')">
            Try again
        </button>
    </span>
    <span
        v-else-if="updated"
        class="flex items-center gap-1 text-[11px] text-emerald-400"
        title="Changed in another tab or device"
    >
        <Icon name="heroicons:arrow-path" size="12" />
        <span class="hidden sm:inline">Updated</span>
    </span>
    <span
        v-else-if="status === 'saving'"
        class="text-dim flex items-center gap-1 text-[11px]"
        title="Saving"
    >
        <Icon name="svg-spinners:ring-resize" size="12" />
        <span class="hidden sm:inline">Saving</span>
    </span>
    <span
        v-else-if="status === 'saved'"
        class="text-dim flex items-center gap-1 text-[11px]"
        title="Saved on your account"
    >
        <Icon name="heroicons:cloud" size="12" />
        <span class="hidden sm:inline">Saved</span>
    </span>
</template>
