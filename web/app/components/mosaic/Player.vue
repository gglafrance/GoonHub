<script setup lang="ts">
import type MosaicTileComponent from '~/components/mosaic/Tile.vue';
import type { PickedItem } from '~/utils/picker';
import type { MosaicSource } from '~/utils/mosaic';

// Mosaic player (docs/MOSAIC.md): up to MOSAIC_MAX_TILES scenes and markers playing at once,
// each with its own sound (any number of tiles can be heard together). The page owning it keeps
// the state: the URL of a draft (pages/mosaic/new.vue) or the server for a saved mosaic
// (pages/mosaic/[uuid].vue). No view, history or resume point is recorded for the tiles.
const props = defineProps<{
    mosaic: ReturnType<typeof useMosaic>;
}>();

type TileApi = InstanceType<typeof MosaicTileComponent>;

const maxTiles = MOSAIC_MAX_TILES;
const mosaic = props.mosaic;
const { tiles, master, focusIndex } = mosaic;
const { shortcutsVisible } = useCommandPalette();

const rootEl = ref<HTMLElement | null>(null);
const gridEl = ref<HTMLElement | null>(null);
// Where each tile goes (smart or grid layout), from the size of the grid box
const tileLayout = useMosaicTileLayout(mosaic, gridEl);
// O all and the O of each tile (docs/MOSAIC.md, "O")
const jizz = useMosaicJizz(mosaic);
const selectedUid = ref<number | null>(null);
const pausedByUid = reactive(new Map<number, boolean>());
const tileRefs = new Map<number, TileApi>();
const fullscreen = ref(false);

// Picker: add tiles, or replace the source of one
const pickerMode = ref<'add' | 'replace' | null>(null);
const replaceUid = ref<number | null>(null);

const playing = computed(() => tiles.value.some((t) => pausedByUid.get(t.uid) === false));
const pickerExclude = computed(() => ({
    scenes: tiles.value.flatMap((t) => (t.source.kind === 'scene' ? [t.source.sceneId] : [])),
    markers: tiles.value.flatMap((t) => (t.source.kind === 'marker' ? [t.source.markerId] : [])),
}));
const pickerMax = computed(() =>
    pickerMode.value === 'add' ? MOSAIC_MAX_TILES - tiles.value.length : 1,
);

const setTileRef = (uid: number, el: unknown) => {
    if (el) tileRefs.set(uid, el as TileApi);
    else tileRefs.delete(uid);
};

// Every tile, or the selected one
const targets = (selectedOnly: boolean): TileApi[] => {
    if (selectedOnly && selectedUid.value !== null) {
        const t = tileRefs.get(selectedUid.value);
        return t ? [t] : [];
    }
    return tiles.value.flatMap((t) => tileRefs.get(t.uid) ?? []);
};

const togglePlayAll = () => {
    const pause = playing.value;
    for (const t of targets(false)) {
        if (pause) t.pause();
        else t.play();
    }
};
const randomAll = () => targets(false).forEach((t) => t.randomSeek());

// Picker

// The modals are outside the fullscreen element: leave it first
const leaveFullscreen = () => {
    if (document.fullscreenElement) void document.exitFullscreen().catch(() => {});
};
const openAdd = () => {
    if (mosaic.full.value) return;
    leaveFullscreen();
    pickerMode.value = 'add';
};
const openReplace = (uid: number) => {
    leaveFullscreen();
    replaceUid.value = uid;
    pickerMode.value = 'replace';
};
const openShortcuts = () => {
    leaveFullscreen();
    shortcutsVisible.value = true;
};
const closePicker = () => {
    pickerMode.value = null;
    replaceUid.value = null;
};
const sourceOf = (item: PickedItem): MosaicSource =>
    item.kind === 'scene'
        ? { kind: 'scene', sceneId: item.scene.id }
        : { kind: 'marker', markerId: item.marker.id };

const onPicked = (items: PickedItem[]) => {
    const markers = pickedMarkers(items);
    if (pickerMode.value === 'replace' && replaceUid.value !== null && items[0]) {
        mosaic.replace(replaceUid.value, sourceOf(items[0]), markers[0]);
    } else {
        mosaic.add(items.map(sourceOf), markers);
    }
    closePicker();
};

// Tiles

const removeTile = (uid: number) => {
    if (selectedUid.value === uid) selectedUid.value = null;
    pausedByUid.delete(uid);
    mosaic.remove(uid);
};
const clearAll = () => {
    selectedUid.value = null;
    pausedByUid.clear();
    mosaic.clear();
};
const selectTile = (uid: number) => {
    selectedUid.value = uid;
};

// Fullscreen of the whole mosaic

const toggleFullscreen = async () => {
    try {
        if (document.fullscreenElement) await document.exitFullscreen();
        else await rootEl.value?.requestFullscreen();
    } catch {
        // refused (iOS Safari has no element fullscreen): nothing to do
    }
};
const onFullscreenChange = () => {
    fullscreen.value = !!document.fullscreenElement && document.fullscreenElement === rootEl.value;
};

// Keyboard

const selectedTile = () => tiles.value.find((t) => t.uid === selectedUid.value);

const onKeydown = (e: KeyboardEvent) => {
    if (pickerMode.value || shortcutsVisible.value || e.defaultPrevented) return;
    const target = e.target as HTMLElement | null;
    if (
        target &&
        (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)
    ) {
        // the sliders keep their arrows
        if (!(target instanceof HTMLInputElement && target.type === 'range' && e.key === ' ')) {
            return;
        }
    }
    const action = mosaicKeyAction(e);
    if (!action) return;
    const sel = selectedTile();
    e.preventDefault();
    switch (action.kind) {
        case 'toggleAll':
            togglePlayAll();
            break;
        case 'toggleSelected':
            if (sel) tileRefs.get(sel.uid)?.toggle();
            else togglePlayAll();
            break;
        case 'select': {
            const tile = tiles.value[action.index];
            if (tile) selectedUid.value = selectedUid.value === tile.uid ? null : tile.uid;
            break;
        }
        case 'muteAll':
            mosaic.toggleMuteAll();
            break;
        case 'unmuteAll':
            mosaic.setAllMuted(false);
            break;
        case 'layout':
            if (tiles.value.length > 1) tileLayout.toggleLayout();
            break;
        case 'jizzAll':
            void jizz.jizzAll();
            break;
        case 'muteSelected':
            if (sel) {
                const a = sel.audio;
                mosaic.setAudio(sel.uid, isAudible(a, 1) ? { ...a, muted: true } : unmuted(a));
            }
            break;
        case 'solo':
            if (sel) mosaic.toggleSolo(sel.uid);
            break;
        case 'volume':
            if (sel) {
                const volume = Math.min(1, Math.max(0, sel.audio.volume + action.delta));
                mosaic.setAudio(sel.uid, {
                    volume,
                    muted: action.delta > 0 ? volume <= 0 : sel.audio.muted || volume <= 0,
                });
            } else {
                master.value = Math.min(1, Math.max(0, master.value + action.delta));
            }
            break;
        case 'seek':
            targets(true).forEach((t) => t.seekBy(action.delta));
            break;
        case 'random':
            targets(!action.all).forEach((t) => t.randomSeek());
            break;
        case 'focus':
            if (sel) mosaic.toggleFocus(sel.uid);
            else mosaic.focusUid.value = null;
            break;
        case 'shuffle':
            mosaic.shuffle();
            break;
        case 'add':
            openAdd();
            break;
        case 'remove':
            if (sel) removeTile(sel.uid);
            break;
        case 'fullscreen':
            void toggleFullscreen();
            break;
        case 'escape':
            if (selectedUid.value !== null) selectedUid.value = null;
            else mosaic.focusUid.value = null;
            break;
        case 'help':
            openShortcuts();
            break;
    }
};

onMounted(() => {
    window.addEventListener('keydown', onKeydown);
    document.addEventListener('fullscreenchange', onFullscreenChange);
});
onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeydown);
    document.removeEventListener('fullscreenchange', onFullscreenChange);
    if (fullscreen.value) leaveFullscreen();
});
</script>

<template>
    <div
        ref="rootEl"
        class="flex flex-col gap-2 px-2 pt-2 pb-2 sm:px-3"
        :class="
            fullscreen
                ? 'bg-void h-screen'
                : 'h-[calc(100dvh-var(--app-header-h,0px)-var(--app-bottom-nav-h,0px))]'
        "
    >
        <MosaicToolbar
            :count="tiles.length"
            :max="maxTiles"
            :playing="playing"
            :any-audible="mosaic.anyAudible.value"
            :all-audible="mosaic.allAudible.value"
            :layout="mosaic.layout.value"
            :jizz="{
                can: jizz.canJizz.value,
                count: jizz.targets.value.sceneIds.length,
                busy: jizz.busy.value,
            }"
            :master="master"
            :focused="focusIndex >= 0"
            :fullscreen="fullscreen"
            @add="openAdd"
            @toggle-play="togglePlayAll"
            @random-all="randomAll"
            @shuffle="mosaic.shuffle()"
            @toggle-mute="mosaic.toggleMuteAll()"
            @unmute-all="mosaic.setAllMuted(false)"
            @jizz-all="jizz.jizzAll()"
            @update:layout="mosaic.layout.value = $event"
            @update:master="master = $event"
            @exit-focus="mosaic.focusUid.value = null"
            @fullscreen="toggleFullscreen"
            @shortcuts="openShortcuts"
            @clear="clearAll"
        >
            <template v-if="$slots.title" #title>
                <slot name="title" />
            </template>
        </MosaicToolbar>

        <MosaicEmptyState v-if="tiles.length === 0" class="min-h-0 flex-1" @add="openAdd" />

        <!-- Tiles placed by the layout (absolute boxes); the DOM order never changes, so
             moving a tile never reloads its video -->
        <div v-else ref="gridEl" class="relative min-h-0 flex-1">
            <div
                v-for="tile in tileLayout.stableTiles.value"
                :key="tile.uid"
                class="absolute"
                :class="{ 'mosaic-tile-glide': !tileLayout.resizing.value }"
                :style="tileLayout.tileStyle(tile.uid)"
            >
                <MosaicTile
                    :ref="(el) => setTileRef(tile.uid, el)"
                    :tile="tile"
                    :info="mosaic.info(tile)"
                    :index="tileLayout.tileIndex(tile.uid)"
                    :master="master"
                    :selected="selectedUid === tile.uid"
                    :focused="tileLayout.tileIndex(tile.uid) === focusIndex"
                    :solo="mosaic.isSoloTile(tile.uid)"
                    :can-jizz="jizz.canJizz.value"
                    :jizz-count="jizz.countOf(tile)"
                    @jizz="jizz.jizzTile(tile)"
                    @select="selectTile(tile.uid)"
                    @update:audio="mosaic.setAudio(tile.uid, $event)"
                    @solo="mosaic.toggleSolo(tile.uid)"
                    @focus="mosaic.toggleFocus(tile.uid)"
                    @replace="openReplace(tile.uid)"
                    @remove="removeTile(tile.uid)"
                    @reload="mosaic.reloadTile(tile)"
                    @paused="pausedByUid.set(tile.uid, $event)"
                />
            </div>
        </div>

        <PickerModal
            :visible="pickerMode !== null"
            :tabs="['scenes', 'markers']"
            :multiple="pickerMode === 'add'"
            :max="pickerMax"
            :exclude="pickerExclude"
            :title="pickerMode === 'replace' ? 'Replace the video' : 'Add to the mosaic'"
            :confirm-label="pickerMode === 'replace' ? 'Replace' : 'Add'"
            excluded-label="In the mosaic"
            @picked="onPicked"
            @close="closePicker"
        />
    </div>
</template>

<style scoped>
/* A tile moved by the layout glides to its new place (its video goes on playing) */
.mosaic-tile-glide {
    transition:
        left 0.22s ease,
        top 0.22s ease,
        width 0.22s ease,
        height 0.22s ease;
}

@media (prefers-reduced-motion: reduce) {
    .mosaic-tile-glide {
        transition: none;
    }
}
</style>
