<script setup lang="ts">
import type { RankedType, RatingsPreview } from '~/types/duels';

// Turns the ranking into star ratings (docs/DUELS.md, "From a ranking to ratings"): a range of
// stars, the exact changes, then an explicit confirmation. Ratings given by hand are kept
// unless asked. Nothing is written before "Apply".
const props = defineProps<{ type: RankedType; ranked: number }>();
const emit = defineEmits<{ close: [] }>();

const api = useApiDuels();
const STARS = [0.5, 1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5];
const min = ref(1);
const max = ref(5);
const overwrite = ref(false);
const preview = ref<RatingsPreview | null>(null);
const loading = ref(false);
const applying = ref(false);
const error = ref('');
const applied = ref(0);

let seq = 0;
async function load() {
    const mine = ++seq;
    error.value = '';
    preview.value = null;
    if (min.value > max.value) {
        loading.value = false;
        return;
    }
    loading.value = true;
    try {
        const res = await api.previewRatings(props.type, min.value, max.value, overwrite.value);
        if (mine === seq) preview.value = res;
    } catch (e) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load';
    } finally {
        if (mine === seq) loading.value = false;
    }
}
watch([min, max, overwrite], load, { immediate: true });

// The server previews and writes a bounded number of changes at a time
const remaining = computed(() =>
    preview.value ? preview.value.total_changes - preview.value.changes.length : 0,
);

async function apply() {
    if (!preview.value?.changes.length || applying.value) return;
    applying.value = true;
    error.value = '';
    try {
        const n = await api.applyRatings(props.type, preview.value.changes);
        await load();
        applied.value += n;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save';
    } finally {
        applying.value = false;
    }
}
const select = `border-border bg-void/80 rounded-md border px-2 py-1 text-xs text-white
    outline-none`;
</script>

<template>
    <DuelsModal
        title="Turn the ranking into ratings"
        icon="heroicons:star"
        wide
        @close="emit('close')"
    >
        <p class="text-dim mb-3 text-xs">
            Your {{ rankedCount(ranked, type) }} with a reliable rank are spread evenly over the
            stars you choose, the best ones at the top. Nothing changes until you apply.
        </p>
        <div class="mb-4 flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-white/80">
            <label class="flex items-center gap-2">
                From
                <select v-model.number="min" :class="select">
                    <option v-for="s in STARS" :key="s" :value="s" class="bg-panel">{{ s }}</option>
                </select>
            </label>
            <label class="flex items-center gap-2">
                to
                <select v-model.number="max" :class="select">
                    <option v-for="s in STARS" :key="s" :value="s" class="bg-panel">{{ s }}</option>
                </select>
                stars
            </label>
            <label class="flex items-center gap-2">
                <UiToggle v-model="overwrite" />
                Replace the ratings I already gave
            </label>
        </div>
        <p v-if="min > max" class="text-lava text-xs">The first number must be the lowest.</p>
        <UiErrorAlert v-if="error" :message="error" class="mb-3" />
        <p v-if="applied" class="text-emerald mb-3 text-xs">
            {{ applied }} rating{{ applied === 1 ? '' : 's' }} saved.
        </p>
        <div v-if="loading" class="flex justify-center py-8"><LoadingSpinner /></div>
        <template v-else-if="preview">
            <p class="text-dim mb-2 text-xs">
                {{ preview.total_changes }} to change, {{ preview.unchanged }} already
                right<template v-if="preview.kept_rated"
                    >, {{ preview.kept_rated }} kept as you rated them</template
                >.
                <template v-if="remaining > 0">
                    The first {{ preview.changes.length }} are applied at once, then the next ones.
                </template>
            </p>
            <ul class="divide-border divide-y">
                <li
                    v-for="c in preview.changes"
                    :key="c.item.id"
                    class="flex items-center gap-3 py-1.5 text-xs"
                >
                    <span class="text-dim w-9 text-right font-mono">{{ c.rank }}</span>
                    <span class="min-w-0 flex-1 truncate text-white">
                        {{ c.item.name || 'Untitled' }}
                    </span>
                    <span class="text-dim shrink-0 font-mono">
                        {{ c.current > 0 ? c.current.toFixed(1) : 'none' }}
                    </span>
                    <Icon name="heroicons:arrow-right" size="12" class="text-dim shrink-0" />
                    <span class="text-lava w-8 shrink-0 text-right font-mono">
                        {{ c.rating.toFixed(1) }}
                    </span>
                </li>
            </ul>
        </template>
        <template #footer>
            <button
                type="button"
                class="text-dim px-3 py-1.5 text-xs hover:text-white"
                @click="emit('close')"
            >
                Close
            </button>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white disabled:opacity-50"
                :disabled="!preview?.changes.length || applying || loading"
                @click="apply"
            >
                {{
                    applying
                        ? 'Saving...'
                        : `Apply ${preview?.changes.length ?? 0} rating${preview?.changes.length === 1 ? '' : 's'}`
                }}
            </button>
        </template>
    </DuelsModal>
</template>
