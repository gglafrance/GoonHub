<script setup lang="ts">
import type { PmvMoment } from '~/types/pmv';
import type { PmvEditor } from '~/composables/usePmvEditor';
import type { PickedItem } from '~/utils/picker';

// Another excerpt for a cut: suggestions of the generator, or one chosen by hand.
const props = defineProps<{ editor: PmvEditor; index: number }>();
const emit = defineEmits<{ replaced: [] }>();
const { draft, media } = props.editor;

const moments = shallowRef<PmvMoment[]>([]);
const searching = ref(false);
const picking = ref(false);
const error = ref('');
let variant = 0;
let request: AbortController | null = null;

const suggest = async () => {
    request?.abort();
    const mine = (request = new AbortController());
    searching.value = true;
    error.value = '';
    try {
        moments.value = await props.editor.alternatives(props.index, variant++, mine.signal);
    } catch (e) {
        if (!mine.signal.aborted) error.value = (e as Error).message;
    } finally {
        if (request === mine) searching.value = false;
    }
};
// The suggestions belong to a cut
watch(
    () => draft.value?.cuts[props.index]?.id,
    () => {
        request?.abort();
        searching.value = false;
        moments.value = [];
        error.value = '';
        variant = 0;
    },
);
onBeforeUnmount(() => request?.abort());

const use = (m: PmvMoment) => {
    props.editor.replaceWith(props.index, m);
    emit('replaced');
};
const onPicked = async (items: PickedItem[]) => {
    picking.value = false;
    const item = items[0];
    if (!item) return;
    try {
        const found = await props.editor.resolvePicked(
            item.kind === 'scene' ? [item.scene.id] : [],
            item.kind === 'marker' ? [item.marker.id] : [],
        );
        // A scene has several passages: the user chooses, the first one is used
        if (found[0]) use(found[0]);
        moments.value = found.length > 1 ? found : [];
        if (!found.length) error.value = 'Nothing in it can be used.';
    } catch (e) {
        error.value = (e as Error).message;
    }
};

const button = `border-border bg-surface text-dim flex items-center gap-1.5 rounded-lg border px-2.5
    py-1.5 text-xs transition-colors hover:text-white disabled:opacity-40`;
</script>

<template>
    <div class="space-y-2">
        <div class="flex gap-1.5">
            <button type="button" :class="button" :disabled="searching" @click="suggest">
                <Icon name="heroicons:sparkles" size="13" />
                {{ moments.length ? 'Other excerpts' : 'Replace the excerpt' }}
            </button>
            <button type="button" :class="button" @click="picking = true">
                <Icon name="heroicons:magnifying-glass" size="13" />
                Choose
            </button>
        </div>
        <UiErrorAlert v-if="error" :message="error" />
        <LoadingSpinner v-if="searching" size="sm" />
        <ul class="grid grid-cols-3 gap-2 lg:grid-cols-2 xl:grid-cols-3">
            <li v-for="(m, k) in moments" :key="k">
                <button type="button" class="w-full text-left" @click="use(m)">
                    <PmvMomentThumb
                        :scene-id="m.scene_id"
                        :marker-id="m.marker_id"
                        :media="media"
                    />
                    <span class="text-dim mt-0.5 block truncate text-[10px]">
                        {{ m.label || media.scenes[m.scene_id]?.title }}
                    </span>
                </button>
            </li>
        </ul>

        <PickerModal
            :visible="picking"
            title="Choose an excerpt"
            confirm-label="Use"
            @picked="onPicked"
            @close="picking = false"
        />
    </div>
</template>
