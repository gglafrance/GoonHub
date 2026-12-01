<script setup lang="ts">
// "Watch later" toggle of a scene or a marker (docs/WATCH_LATER.md): one click adds it to the
// user's queue or takes it out. Hidden without the permissions (watch_later:use, and
// watch_later:markers for a marker). Inside a link (cards), the click does not follow it.
//   card: hover action of a scene card (top right, like the selection checkbox on the left),
//         always shown while the scene is queued
//   icon: over a marker card; row: in a marker row (watch page Markers tab); bar: a labelled
//   button (watch page bar)
const props = withDefaults(
    defineProps<{
        sceneId?: number;
        markerId?: number;
        variant?: 'card' | 'icon' | 'row' | 'bar';
    }>(),
    { sceneId: undefined, markerId: undefined, variant: 'bar' },
);

const store = useWatchLaterStore();
const busy = ref(false);

const isMarker = computed(() => props.markerId !== undefined);
const allowed = computed(() => (isMarker.value ? store.canQueueMarkers : store.canUse));
const queued = computed(() =>
    isMarker.value ? store.hasMarker(props.markerId!) : store.hasScene(props.sceneId ?? 0),
);
const label = computed(() => (queued.value ? 'Remove from Watch later' : 'Add to Watch later'));

const toggle = async (event: MouseEvent) => {
    event.preventDefault();
    event.stopPropagation();
    if (busy.value) return;
    busy.value = true;
    try {
        if (isMarker.value) await store.toggleMarker(props.markerId!);
        else if (props.sceneId) await store.toggleScene(props.sceneId);
    } catch {
        // the store reloads the real state
    } finally {
        busy.value = false;
    }
};

// A shift-click would also extend the page's text selection
const onMousedown = (event: MouseEvent) => {
    if (event.shiftKey) event.preventDefault();
};
</script>

<template>
    <template v-if="allowed">
        <button
            v-if="variant === 'card'"
            type="button"
            class="flex h-5 w-5 items-center justify-center rounded border transition-all"
            :class="
                queued
                    ? 'bg-lava border-lava text-white'
                    : `bg-void/60 pointer-events-none border-white/30 text-white/70 opacity-0
                        backdrop-blur-sm group-hover:pointer-events-auto group-hover:opacity-100
                        hover:border-white/50 hover:text-white focus-visible:pointer-events-auto
                        focus-visible:opacity-100`
            "
            :title="label"
            :aria-label="label"
            :aria-pressed="queued"
            :disabled="busy"
            @mousedown="onMousedown"
            @click="toggle"
        >
            <Icon :name="queued ? 'heroicons:clock-solid' : 'heroicons:clock'" size="12" />
        </button>
        <button
            v-else-if="variant === 'icon'"
            type="button"
            class="flex h-6 w-6 items-center justify-center rounded backdrop-blur-sm
                transition-colors"
            :class="
                queued
                    ? 'bg-lava/90 hover:bg-lava text-white'
                    : 'hover:bg-lava/80 bg-black/70 text-white/90'
            "
            :title="label"
            :aria-label="label"
            :aria-pressed="queued"
            :disabled="busy"
            @click="toggle"
        >
            <Icon :name="queued ? 'heroicons:clock-solid' : 'heroicons:clock'" size="13" />
        </button>
        <button
            v-else-if="variant === 'row'"
            type="button"
            class="hover:bg-surface-hover flex shrink-0 items-center justify-center rounded p-1.5
                transition-all focus-visible:opacity-100"
            :class="
                queued ? 'text-lava' : 'text-dim opacity-0 group-hover:opacity-100 hover:text-white'
            "
            :title="label"
            :aria-label="label"
            :aria-pressed="queued"
            :disabled="busy"
            @click="toggle"
        >
            <Icon :name="queued ? 'heroicons:clock-solid' : 'heroicons:clock'" size="12" />
        </button>
        <button
            v-else
            type="button"
            class="flex h-6 shrink-0 items-center gap-1.5 rounded-md border px-2 text-[11px]
                font-medium transition-all"
            :class="
                queued
                    ? 'border-lava/40 bg-lava/10 text-lava hover:bg-lava/20'
                    : 'border-border bg-panel text-dim hover:border-lava/30 hover:text-lava'
            "
            :title="`${label} (W)`"
            :aria-pressed="queued"
            :disabled="busy"
            @click="toggle"
        >
            <Icon :name="queued ? 'heroicons:clock-solid' : 'heroicons:clock'" size="12" />
            <span class="hidden sm:inline">{{ queued ? 'In Watch later' : 'Watch later' }}</span>
        </button>
    </template>
</template>
