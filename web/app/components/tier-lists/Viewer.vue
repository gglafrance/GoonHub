<script setup lang="ts">
import type { SceneListItem } from '~/types/scene';
import type { TierListItem } from '~/types/tierLists';
import type { ViewerClip } from '~/composables/useTierViewerPlayer';
import type Stage from './viewer/Stage.vue';

// The viewer of a tier list, over the page (docs/TIER_LISTS.md, "Viewer"): the video of the item
// (the range of a marker, the best videos of an actor or studio), its place in the list, and
// what comes next. The item, the order and the URL are those of useTierViewer.
const props = defineProps<{ item: TierListItem }>();

const BEST_VIDEOS = 12;

const viewer = useTierViewerContext();
const editor = useTierListEditorContext();
const actions = useTierItemActions();
const { fetchActorScenes } = useApiActors();
const { fetchStudioScenes } = useApiStudios();
const { formatDuration } = useFormatter();
const { tiers, canEdit } = editor;
const { nextId, previousId, upNext, position, autoNext, scope, playing } = viewer;

// The best videos of an actor or studio, kept while the viewer is open

const isEntity = (i: TierListItem) => i.type === 'actor' || i.type === 'studio';
const cache = new Map<number, SceneListItem[]>();
const best = shallowRef<SceneListItem[] | null>(null);
const bestFailed = ref(false);
const bestIndex = ref(0);

async function fetchBest(item: TierListItem): Promise<SceneListItem[]> {
    const read = item.type === 'actor' ? fetchActorScenes : fetchStudioScenes;
    const sorted = (sort: string) =>
        read(item.uuid!, 1, BEST_VIDEOS, '', sort, item.name, undefined, 'rating') as Promise<{
            data: SceneListItem[];
            ratings?: Record<string, number>;
        }>;
    const [rated, viewed] = await Promise.all([
        sorted('my_rating_desc'),
        sorted('view_count_desc'),
    ]);
    return bestVideos(rated.data ?? [], rated.ratings ?? {}, viewed.data ?? [], BEST_VIDEOS);
}
watch(
    () => props.item.id,
    async (id) => {
        bestIndex.value = 0;
        bestFailed.value = false;
        best.value = cache.get(id) ?? null;
        if (!isEntity(props.item) || best.value) return;
        try {
            const found = await fetchBest(props.item);
            cache.set(id, found);
            if (props.item.id === id) best.value = found;
        } catch {
            if (props.item.id === id) bestFailed.value = true;
        }
    },
    { immediate: true },
);

const clip = computed<ViewerClip | null>(() => {
    const i = props.item;
    if (isEntity(i)) {
        const scene = best.value?.[bestIndex.value];
        return scene ? { key: `${i.id}:${scene.id}`, sceneId: scene.id } : null;
    }
    if (!i.scene_id) return null;
    return {
        key: `${i.id}:${i.start ?? ''}-${i.end ?? ''}`,
        sceneId: i.scene_id,
        marker: i.type === 'marker' ? { start: i.start ?? 0, end: i.end } : undefined,
    };
});

const videoEl = ref<HTMLVideoElement | null>(null);
const bindVideo = (el: unknown) => (videoEl.value = el as HTMLVideoElement | null);
const player = useTierViewerPlayer(videoEl, {
    clip: () => clip.value,
    onFinished: () => {
        if (!autoNext.value) return false;
        // The other best videos of an actor or studio come before the next one
        if (isEntity(props.item) && bestIndex.value + 1 < (best.value?.length ?? 0)) {
            bestIndex.value++;
            return true;
        }
        return viewer.step(1);
    },
});
const { time } = player;
watch(
    [() => upNext.value[0], () => player.status.value],
    ([next, status]) => {
        if (status === 'ready' && next && !isEntity(next)) player.preload(next.scene_id);
    },
    { immediate: true },
);

const poster = computed(() => {
    const scene = isEntity(props.item) ? best.value?.[bestIndex.value] : null;
    if (scene) return scene.thumbnail_path ? `/thumbnails/${scene.id}?size=lg` : null;
    return rankedItemImage(props.item, 'lg');
});

const title = computed(() => {
    if (!playing.value) return editor.list.value?.name ?? '';
    const s = scope.value;
    return s.kind === 'tier' ? `Playing ${tierLabel(tiers.value, s.tier)}` : 'Playing the list';
});

const move = (tier: string) => {
    if (canEdit.value && tier !== props.item.tier) editor.move([props.item.id], tier);
};

// Keys and focus. A key of a control used from the keyboard stays its own

const root = ref<HTMLElement | null>(null);
const stage = ref<InstanceType<typeof Stage> | null>(null);

function onKeydown(e: KeyboardEvent) {
    const target = e.target as HTMLElement;
    // A menu over the viewer (add to a mosaic) has its own keys
    if (!root.value?.contains(target) && target.closest('[role="dialog"]')) return;
    if (e.key === 'Tab') {
        keepFocus(e);
        return;
    }
    const isInput = target.tagName === 'INPUT' || target.tagName === 'SELECT';
    if (isInput && e.key.startsWith('Arrow') && target.matches(':focus-visible')) return;
    if (e.key === ' ' && target.matches('button:focus-visible, a:focus-visible')) return;
    const action = viewerKeyAction(e, canEdit.value ? tiers.value : []);
    if (!action) return;
    e.preventDefault();
    stage.value?.poke();
    switch (action.kind) {
        case 'tier':
            if (!e.repeat) move(action.tier);
            break;
        case 'step':
            viewer.step(action.step);
            break;
        case 'seek':
            player.seekBy(action.delta);
            break;
        case 'volume':
            player.changeVolume(action.delta);
            break;
        case 'toggle':
            player.toggle();
            break;
        case 'mute':
            player.toggleMute();
            break;
        case 'fullscreen':
            void stage.value?.toggleFullscreen();
            break;
        case 'like':
            if (!e.repeat) void actions.toggleLike(props.item);
            break;
        case 'close':
            if (document.fullscreenElement) void document.exitFullscreen().catch(() => {});
            else viewer.close();
    }
}
function keepFocus(e: KeyboardEvent) {
    const all = [
        ...(root.value?.querySelectorAll<HTMLElement>('a[href], button, input, [tabindex="0"]') ??
            []),
    ].filter((el) => !el.hasAttribute('disabled') && el.offsetParent !== null);
    const first = all[0];
    const last = all[all.length - 1];
    if (!first || !last) return;
    const inside = root.value!.contains(document.activeElement);
    const at = document.activeElement;
    if (e.shiftKey ? !inside || at === first || at === root.value : !inside || at === last) {
        e.preventDefault();
        (e.shiftKey ? last : first).focus();
    }
}

let overflow = '';
onMounted(() => {
    overflow = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    window.addEventListener('keydown', onKeydown);
    root.value?.focus({ preventScroll: true });
});
onBeforeUnmount(() => {
    document.body.style.overflow = overflow;
    window.removeEventListener('keydown', onKeydown);
});
</script>

<template>
    <Teleport to="body">
        <div
            ref="root"
            tabindex="-1"
            role="dialog"
            aria-modal="true"
            :aria-label="item.name || 'Untitled'"
            class="bg-void fixed inset-0 z-[60] flex flex-col outline-none lg:flex-row"
        >
            <div
                class="relative h-[42dvh] shrink-0 lg:h-auto! lg:min-w-0 lg:flex-1
                    landscape:h-[60dvh]"
            >
                <TierListsViewerStage
                    ref="stage"
                    v-model:auto-next="autoNext"
                    :player="player"
                    :bind-video="bindVideo"
                    :poster="poster"
                    :has-previous="previousId !== 0"
                    :has-next="nextId !== 0"
                    @step="viewer.step($event)"
                />
            </div>

            <aside
                class="border-border bg-panel flex min-h-0 flex-1 flex-col border-t lg:w-92
                    lg:flex-none lg:border-t-0 lg:border-l"
            >
                <header class="border-border flex items-center gap-2 border-b px-4 py-2.5">
                    <span class="text-muted min-w-0 flex-1 truncate text-xs">{{ title }}</span>
                    <span class="text-dim font-mono text-[11px] tabular-nums">
                        {{ position.at }}/{{ position.of }}
                    </span>
                    <button
                        type="button"
                        class="text-muted flex h-8 w-8 items-center justify-center rounded-lg
                            transition-colors hover:bg-white/10 hover:text-white"
                        title="Close (Esc)"
                        aria-label="Close the viewer"
                        @click="viewer.close()"
                    >
                        <Icon name="heroicons:x-mark" size="20" />
                    </button>
                </header>
                <div
                    class="min-h-0 flex-1 space-y-5 overflow-y-auto overscroll-contain p-4
                        pb-[max(1rem,env(safe-area-inset-bottom))]"
                >
                    <UiErrorAlert v-if="editor.error.value" :message="editor.error.value" />
                    <TierListsViewerInfo
                        :item="item"
                        :at="time"
                        @move="move"
                        @rate="actions.rate(item, $event)"
                        @like="actions.toggleLike(item)"
                    />

                    <section v-if="isEntity(item)">
                        <h3 class="mb-1.5 text-xs font-semibold text-white">Best videos</h3>
                        <p v-if="bestFailed" class="text-dim text-xs">
                            The videos could not be loaded.
                        </p>
                        <LoadingSpinner v-else-if="!best" size="sm" />
                        <p v-else-if="!best.length" class="text-dim text-xs">No video.</p>
                        <TierListsViewerThumb
                            v-for="(s, i) in best ?? []"
                            :key="s.id"
                            :image="s.thumbnail_path ? `/thumbnails/${s.id}` : null"
                            :name="s.title"
                            :detail="s.duration ? formatDuration(s.duration) : ''"
                            :active="i === bestIndex"
                            @click="bestIndex = i"
                        />
                    </section>

                    <section v-if="upNext.length">
                        <h3 class="mb-1.5 text-xs font-semibold text-white">Next</h3>
                        <TierListsViewerThumb
                            v-for="n in upNext"
                            :key="n.id"
                            :image="rankedItemImage(n)"
                            :name="n.name || 'Untitled'"
                            :detail="n.duration ? formatDuration(n.duration) : rankedItemDetail(n)"
                            :contain="n.type === 'studio'"
                            @click="viewer.goTo(n.id)"
                        >
                            <TierListsTierChip
                                v-if="tiers.find((t) => t.key === n.tier)"
                                :tier="tiers.find((t) => t.key === n.tier)!"
                            />
                        </TierListsViewerThumb>
                    </section>
                </div>
            </aside>
        </div>
    </Teleport>
</template>
