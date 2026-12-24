<script setup lang="ts">
import type { LibraryMapGrouping } from '~/types/libraryMap';

// "Expedition": a few scenes never watched, played in a row. From the place shown, from one of
// its dark zones picked at random, or from anywhere in the dark.
const props = defineProps<{
    path: string[];
    /** Name of the place shown, '' for the whole library */
    place: string;
    /** What its zones are, '' on a list of scenes */
    by: LibraryMapGrouping | '';
    /** Scenes left to explore here */
    left: number;
}>();

const store = useLibraryMapStore();
const { start } = useExpedition();

const open = ref(false);
const root = ref<HTMLElement | null>(null);
const count = ref(5);
const starting = ref('');
const error = ref('');

const max = computed(() => store.status?.expedition_max ?? 20);
watch(
    () => store.status?.expedition_default,
    (n) => {
        if (n) count.value = n;
    },
    { immediate: true },
);

const choices = computed(() => {
    const list = [];
    if (props.by) {
        list.push({
            id: 'dark',
            icon: 'heroicons:moon',
            label: `A dark ${mapGrouping(props.by).one}`,
            hint: 'One of the least explored, picked at random',
            path: props.path,
            place: props.place,
            pick: props.by,
        });
    }
    if (props.path.length) {
        list.push({
            id: 'here',
            icon: 'heroicons:map-pin',
            label: `In ${props.place || 'this zone'}`,
            hint: `${formatMapCount(props.left)} left to explore`,
            path: props.path,
            place: props.place,
            pick: '' as const,
        });
    }
    list.push({
        id: 'anywhere',
        icon: 'heroicons:globe-alt',
        label: 'Anywhere in the dark',
        hint: 'From the whole library',
        path: [],
        place: '',
        pick: '' as const,
    });
    return list;
});

const go = async (choice: (typeof choices.value)[number]) => {
    if (starting.value) return;
    starting.value = choice.id;
    error.value = '';
    try {
        const n = Math.min(max.value, Math.max(1, Math.round(count.value) || 1));
        await start({ path: choice.path, place: choice.place, pick: choice.pick, count: n });
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The expedition could not start';
    } finally {
        starting.value = '';
    }
};

const onOutside = (e: PointerEvent) => {
    if (open.value && !root.value?.contains(e.target as Node)) open.value = false;
};
onMounted(() => document.addEventListener('pointerdown', onOutside));
onBeforeUnmount(() => document.removeEventListener('pointerdown', onOutside));
</script>

<template>
    <div ref="root" class="relative" @keydown.esc.stop="open = false">
        <button
            type="button"
            class="bg-lava text-on-lava flex h-8 items-center gap-1.5 rounded-lg px-3 text-xs
                font-semibold transition-opacity hover:opacity-90"
            :aria-expanded="open"
            aria-haspopup="true"
            @click="open = !open"
        >
            <Icon name="heroicons:rocket-launch" size="14" />
            Expedition
        </button>
        <div
            v-if="open"
            class="border-border bg-panel absolute top-full right-0 z-50 mt-2 w-72
                max-w-[calc(100vw-2rem)] rounded-xl border p-3 shadow-2xl"
        >
            <p class="text-dim text-[11px]">
                Scenes you never watched, played one after the other. Then see what they uncovered.
            </p>
            <label class="mt-3 flex items-center justify-between gap-3 text-xs text-white">
                Number of scenes
                <input
                    v-model.number="count"
                    type="number"
                    min="1"
                    :max="max"
                    class="border-border bg-surface w-16 rounded-md border px-2 py-1 text-right
                        text-xs text-white"
                />
            </label>
            <div class="mt-3 space-y-1.5">
                <button
                    v-for="c in choices"
                    :key="c.id"
                    type="button"
                    class="border-border hover:border-lava/40 hover:bg-lava/5 flex w-full
                        items-center gap-2.5 rounded-lg border px-2.5 py-2 text-left
                        disabled:opacity-50"
                    :disabled="!!starting"
                    @click="go(c)"
                >
                    <Icon
                        :name="starting === c.id ? 'heroicons:arrow-path' : c.icon"
                        size="16"
                        class="text-lava shrink-0"
                    />
                    <span class="min-w-0">
                        <span class="block truncate text-xs font-medium text-white">
                            {{ c.label }}
                        </span>
                        <span class="text-dim block truncate text-[11px]">{{ c.hint }}</span>
                    </span>
                </button>
            </div>
            <p v-if="error" class="text-lava mt-2 text-[11px]" role="alert">{{ error }}</p>
        </div>
    </div>
</template>
