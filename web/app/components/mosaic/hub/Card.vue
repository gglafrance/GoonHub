<script setup lang="ts">
import type { SavedMosaic } from '~/types/mosaic';

// A saved mosaic on the hub (docs/MOSAIC.md): a small grid of its tiles, its name, tile count
// and last change; open, rename (inline), duplicate and delete.
const props = defineProps<{
    mosaic: SavedMosaic;
    maxTiles: number;
}>();

const emit = defineEmits<{
    rename: [name: string];
    duplicate: [];
    delete: [];
}>();

const previews = computed(() => mosaicPreviewIds(props.mosaic, props.maxTiles));
const columns = computed(() => mosaicPreviewColumns(previews.value.length));
const to = computed(() => mosaicPath(props.mosaic.uuid));

const renaming = ref(false);
const draft = ref('');
const input = ref<HTMLInputElement | null>(null);

const startRename = async () => {
    draft.value = props.mosaic.name;
    renaming.value = true;
    await nextTick();
    input.value?.select();
};

const confirmRename = () => {
    if (!renaming.value) return;
    renaming.value = false;
    const name = draft.value.trim();
    if (name && name !== props.mosaic.name) emit('rename', name);
};

const actionClass = `text-dim hover:bg-surface-hover flex h-7 w-7 items-center justify-center
    rounded-md transition-colors hover:text-white`;
</script>

<template>
    <div
        class="border-border bg-panel hover:border-lava/30 group flex flex-col overflow-hidden
            rounded-xl border transition-all"
    >
        <NuxtLink
            :to="to"
            class="bg-void relative block aspect-video"
            :title="`Open ${mosaic.name}`"
        >
            <div
                v-if="previews.length > 0"
                class="grid h-full w-full gap-px"
                :style="{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }"
            >
                <div
                    v-for="(id, i) in previews"
                    :key="i"
                    class="bg-surface relative min-h-0 overflow-hidden"
                >
                    <img
                        v-if="id"
                        :src="`/thumbnails/${id}?size=sm`"
                        alt=""
                        loading="lazy"
                        class="h-full w-full object-cover"
                    />
                    <div v-else class="text-dim flex h-full w-full items-center justify-center">
                        <Icon name="heroicons:eye-slash" size="14" />
                    </div>
                </div>
            </div>
            <div
                v-else
                class="text-dim flex h-full w-full flex-col items-center justify-center gap-1"
            >
                <Icon name="heroicons:squares-2x2" size="22" />
                <span class="text-[11px]">Empty</span>
            </div>
            <div
                class="bg-void/40 absolute inset-0 flex items-center justify-center opacity-0
                    transition-opacity group-hover:opacity-100"
            >
                <div
                    class="bg-lava/90 flex h-10 w-10 items-center justify-center rounded-full
                        text-white shadow-lg"
                >
                    <Icon name="heroicons:play-solid" size="18" />
                </div>
            </div>
        </NuxtLink>

        <div class="flex items-start gap-2 px-3 py-2.5">
            <div class="min-w-0 flex-1">
                <input
                    v-if="renaming"
                    ref="input"
                    v-model="draft"
                    maxlength="100"
                    class="border-lava/40 bg-void w-full rounded-md border px-2 py-0.5 text-sm
                        text-white outline-none"
                    aria-label="Name of the mosaic"
                    @keydown.enter.prevent="confirmRename"
                    @keydown.esc.prevent="renaming = false"
                    @blur="confirmRename"
                />
                <NuxtLink
                    v-else
                    :to="to"
                    class="hover:text-lava block truncate text-sm font-semibold text-white"
                >
                    {{ mosaic.name }}
                </NuxtLink>
                <div class="text-dim mt-0.5 flex items-center gap-1.5 text-[11px]">
                    <span
                        class="font-mono"
                        :class="{ 'text-lava': mosaic.tiles.length >= maxTiles }"
                    >
                        {{ mosaic.tiles.length }}/{{ maxTiles }}
                    </span>
                    <span>·</span>
                    <NuxtTime :datetime="mosaic.updated_at" relative />
                </div>
            </div>
            <div class="flex shrink-0 items-center">
                <button
                    type="button"
                    :class="actionClass"
                    title="Rename"
                    aria-label="Rename"
                    @click="startRename"
                >
                    <Icon name="heroicons:pencil-square" size="14" />
                </button>
                <button
                    type="button"
                    :class="actionClass"
                    title="Duplicate"
                    aria-label="Duplicate"
                    @click="emit('duplicate')"
                >
                    <Icon name="heroicons:document-duplicate" size="14" />
                </button>
                <button
                    type="button"
                    :class="[actionClass, 'hover:text-lava']"
                    title="Delete"
                    aria-label="Delete"
                    @click="emit('delete')"
                >
                    <Icon name="heroicons:trash" size="14" />
                </button>
            </div>
        </div>
    </div>
</template>
