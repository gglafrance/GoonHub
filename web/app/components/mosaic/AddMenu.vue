<script setup lang="ts">
import type { MosaicSource } from '~/utils/mosaic';
import type { MosaicAddChoice } from '~/utils/mosaicCollections';

// "Add to mosaic" (docs/MOSAIC.md): a menu listing the user's saved mosaics (most recently used
// first, with their tile count; full ones and those already holding it are disabled), "New
// mosaic" and "Open without saving". The store toasts the result with "Open". Without
// mosaic:save only "Open without saving" is offered; hidden without mosaic:use. Inside a link
// (cards), the click does not follow it.
//   bar: labelled button (watch page bar); icon: over a marker card; row: in a marker row;
//   card: hover action of a scene card; button: a plain labelled button
// choices (watch page): what to add, e.g. the whole video or the A-B loop.
const props = withDefaults(
    defineProps<{
        sources?: MosaicSource[];
        choices?: MosaicAddChoice[];
        /** Choice selected when the menu opens */
        defaultChoice?: number;
        variant?: 'bar' | 'icon' | 'row' | 'card' | 'button';
        label?: string;
        /** Shortcut shown in the title of the button */
        shortcut?: string;
        /** Small tag on the bar button (e.g. "A-B" while the loop is set) */
        badge?: string;
    }>(),
    {
        sources: () => [],
        choices: () => [],
        defaultChoice: 0,
        variant: 'button',
        label: 'Add to mosaic',
        shortcut: '',
        badge: '',
    },
);

const store = useMosaicsStore();
const open = ref(false);
const choice = ref(0);
const busy = ref<string | null>(null);
const trigger = ref<HTMLElement | null>(null);
const panel = ref<HTMLElement | null>(null);
const pos = ref<{ top: number; left: number } | null>(null);
const sheet = ref(false);

const current = computed<MosaicSource[]>(() =>
    props.choices.length > 0 ? (props.choices[choice.value]?.sources ?? []) : props.sources,
);
const keys = computed(() => current.value.map(mosaicSourceKey));
const entries = computed(() => mosaicMenuEntries(store.mosaics, keys.value, store.maxTiles));
const visible = computed(
    () => store.canUse && (props.sources.length > 0 || props.choices.length > 0),
);
const draftTo = computed(() => mosaicLocation(current.value));
const title = computed(() => (props.shortcut ? `${props.label} (${props.shortcut})` : props.label));

const PANEL_WIDTH = 272;

const place = () => {
    sheet.value = window.innerWidth < 640;
    // the wrapper is display: contents (no box): measure the button
    const el = trigger.value?.firstElementChild;
    if (sheet.value || !el) {
        pos.value = null;
        return;
    }
    const r = el.getBoundingClientRect();
    const left = Math.min(Math.max(8, r.right - PANEL_WIDTH), window.innerWidth - PANEL_WIDTH - 8);
    const height = panel.value?.offsetHeight ?? 320;
    let top = r.bottom + 6;
    if (top + height > window.innerHeight - 8) top = Math.max(8, r.top - 6 - height);
    pos.value = { top, left };
};

const show = async () => {
    if (!visible.value) return;
    choice.value = Math.min(
        Math.max(0, props.defaultChoice),
        Math.max(0, props.choices.length - 1),
    );
    open.value = true;
    place();
    if (store.canSave) {
        await store.ensureLoaded();
        await nextTick();
        place();
    }
};

const close = () => {
    open.value = false;
};

const toggle = (event: MouseEvent) => {
    event.preventDefault();
    event.stopPropagation();
    if (open.value) close();
    else void show();
};

const addTo = async (uuid: string) => {
    if (busy.value) return;
    busy.value = uuid;
    await store.addTo(uuid, current.value);
    busy.value = null;
    close();
};

const createNew = async () => {
    if (busy.value || store.atLimit) return;
    busy.value = 'new';
    await store.create(current.value);
    busy.value = null;
    close();
};

const onDocMousedown = (e: MouseEvent) => {
    const target = e.target as Node;
    if (panel.value?.contains(target) || trigger.value?.contains(target)) return;
    close();
};
const onKeydown = (e: KeyboardEvent) => {
    if (e.key === 'Escape') {
        e.stopPropagation();
        close();
    }
};
const onScroll = (e: Event) => {
    if (panel.value && e.target instanceof Node && panel.value.contains(e.target)) return;
    if (!sheet.value) close();
};

watch(open, (isOpen) => {
    if (isOpen) {
        document.addEventListener('mousedown', onDocMousedown, true);
        document.addEventListener('keydown', onKeydown, true);
        window.addEventListener('scroll', onScroll, true);
        window.addEventListener('resize', close);
    } else {
        document.removeEventListener('mousedown', onDocMousedown, true);
        document.removeEventListener('keydown', onKeydown, true);
        window.removeEventListener('scroll', onScroll, true);
        window.removeEventListener('resize', close);
    }
});
onBeforeUnmount(() => {
    open.value = false;
    document.removeEventListener('mousedown', onDocMousedown, true);
    document.removeEventListener('keydown', onKeydown, true);
    window.removeEventListener('scroll', onScroll, true);
    window.removeEventListener('resize', close);
});

// A shift-click would also extend the page's text selection
const onMousedown = (event: MouseEvent) => {
    if (event.shiftKey) event.preventDefault();
};

defineExpose({ open: show, close });
</script>

<template>
    <span v-if="visible" ref="trigger" class="contents">
        <button
            v-if="variant === 'card'"
            type="button"
            class="bg-void/60 pointer-events-none flex h-5 w-5 items-center justify-center rounded
                border border-white/30 text-white/70 opacity-0 backdrop-blur-sm transition-all
                group-hover:pointer-events-auto group-hover:opacity-100 hover:border-white/50
                hover:text-white focus-visible:pointer-events-auto focus-visible:opacity-100"
            :class="{ 'pointer-events-auto opacity-100': open }"
            :title="title"
            :aria-label="label"
            :aria-expanded="open"
            @mousedown="onMousedown"
            @click="toggle"
        >
            <Icon name="heroicons:squares-plus" size="12" />
        </button>
        <button
            v-else-if="variant === 'icon'"
            type="button"
            class="hover:bg-lava/80 flex h-6 w-6 items-center justify-center rounded bg-black/70
                text-white/90 backdrop-blur-sm transition-colors"
            :title="title"
            :aria-label="label"
            :aria-expanded="open"
            @click="toggle"
        >
            <Icon name="heroicons:squares-plus" size="13" />
        </button>
        <button
            v-else-if="variant === 'row'"
            type="button"
            class="text-dim hover:bg-surface-hover flex shrink-0 items-center justify-center rounded
                p-1.5 transition-all hover:text-white focus-visible:opacity-100"
            :class="
                open ? 'opacity-100' : 'group-hover:opacity-100 [@media(hover:hover)]:opacity-0'
            "
            :title="title"
            :aria-label="label"
            :aria-expanded="open"
            @click="toggle"
        >
            <Icon name="heroicons:squares-plus" size="12" />
        </button>
        <button
            v-else-if="variant === 'bar'"
            type="button"
            class="flex h-6 shrink-0 items-center gap-1.5 rounded-md border px-2 text-[11px]
                font-medium transition-all"
            :class="
                open
                    ? 'border-lava/40 bg-lava/10 text-lava'
                    : 'border-border bg-panel text-dim hover:border-lava/30 hover:text-lava'
            "
            :title="title"
            :aria-expanded="open"
            @click="toggle"
        >
            <Icon name="heroicons:squares-plus" size="12" />
            <span class="hidden sm:inline">Mosaic</span>
            <span
                v-if="badge"
                class="bg-lava/20 text-lava rounded px-1 font-mono text-[9px] leading-tight"
                >{{ badge }}</span
            >
        </button>
        <button
            v-else
            type="button"
            class="border-border bg-panel text-dim hover:border-lava/30 flex items-center gap-1.5
                rounded-lg border px-2.5 py-1.5 text-[11px] font-medium transition-all
                hover:text-white"
            :title="title"
            :aria-expanded="open"
            @click="toggle"
        >
            <Icon name="heroicons:squares-plus" size="13" />
            {{ label }}
        </button>

        <Teleport to="body">
            <div
                v-if="open && sheet"
                class="fixed inset-0 z-[70] bg-black/50"
                aria-hidden="true"
                @click="close"
            />
            <div
                v-if="open"
                ref="panel"
                role="dialog"
                :aria-label="label"
                class="border-border bg-panel/95 z-[71] flex flex-col overflow-hidden border
                    shadow-2xl backdrop-blur-md"
                :class="
                    sheet
                        ? `fixed inset-x-0 bottom-0 max-h-[75dvh] rounded-t-2xl
                            pb-[calc(0.5rem+var(--app-bottom-nav-h,0px))]`
                        : 'fixed max-h-[min(420px,80vh)] rounded-xl'
                "
                :style="
                    sheet || !pos
                        ? undefined
                        : { top: `${pos.top}px`, left: `${pos.left}px`, width: `${PANEL_WIDTH}px` }
                "
                @click.stop
            >
                <MosaicAddMenuBody
                    v-model:choice="choice"
                    :label="label"
                    :choices="choices"
                    :entries="entries"
                    :busy="busy"
                    :draft-to="draftTo"
                    @add="addTo"
                    @create="createNew"
                    @close="close"
                />
            </div>
        </Teleport>
    </span>
</template>
