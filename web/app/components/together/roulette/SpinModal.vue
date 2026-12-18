<script setup lang="ts">
import type { Tag } from '~/types/tag';
import type { RouletteFiltersInput, RouletteTagRef, RouletteWatched } from '~/types/together';

// Spin the roulette (members with control): optional filters, prefilled with the lobby's last
// ones, then roulette_spin. The draw itself shows in the room overlay.
defineProps<{
    visible: boolean;
}>();

const emit = defineEmits<{
    close: [];
}>();

const { socket } = useInjectedTogetherRoom();
const { fetchTags } = useApiTags();

const tags = ref<Tag[]>([]);
const include = ref<RouletteTagRef[]>([]);
const exclude = ref<RouletteTagRef[]>([]);
const minMinutes = ref('');
const maxMinutes = ref('');
const minRating = ref<number | null>(null);
const watched = ref<RouletteWatched>('not_all');
const error = ref('');

const settings = computed(() => socket.roulette.value?.settings ?? null);
const settingsText = computed(() => {
    const s = settings.value;
    if (!s) return '';
    const vetoes =
        s.vetoes === 0
            ? 'No vetoes'
            : `${s.vetoes} veto${s.vetoes > 1 ? 'es' : ''} per member ${s.veto_scope === 'round' ? 'per spin' : 'for the session'}, ${s.veto_seconds} s to decide`;
    return `${vetoes}; the scene ${s.then === 'now' ? 'plays at once' : 'plays next'}.`;
});

onMounted(async () => {
    const f = socket.roulette.value?.filters;
    if (f) {
        include.value = [...f.include_tags];
        exclude.value = [...f.exclude_tags];
        minMinutes.value = secondsToMinutes(f.min_duration);
        maxMinutes.value = secondsToMinutes(f.max_duration);
        minRating.value = f.min_rating;
        watched.value = f.watched === 'any' || f.watched === 'none' ? f.watched : 'not_all';
    }
    try {
        const res = (await fetchTags()) as { data?: Tag[] };
        tags.value = res.data ?? [];
    } catch {
        tags.value = [];
    }
});

const clear = () => {
    include.value = [];
    exclude.value = [];
    minMinutes.value = maxMinutes.value = '';
    minRating.value = null;
    watched.value = 'not_all';
};

const spin = () => {
    const filters: RouletteFiltersInput = {
        include_tags: include.value.map((t) => t.id),
        exclude_tags: exclude.value.map((t) => t.id),
        min_duration: minutesToSeconds(minMinutes.value),
        max_duration: minutesToSeconds(maxMinutes.value),
        min_rating: minRating.value,
        watched: watched.value,
    };
    const problem = filtersProblem(filters);
    if (problem) {
        error.value = problem;
        return;
    }
    if (!socket.send({ t: 'roulette_spin', filters })) {
        error.value = 'Not connected';
        return;
    }
    emit('close');
};
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm"
            @click.self="emit('close')"
            @keydown.esc="emit('close')"
        >
            <div
                class="border-border bg-panel mx-3 max-h-[90svh] w-full max-w-md overflow-y-auto
                    rounded-xl border p-5 shadow-2xl"
            >
                <div class="mb-1 flex items-center gap-2">
                    <Icon name="heroicons:sparkles" size="16" class="text-lava" />
                    <h3 class="text-sm font-semibold text-white">Spin the roulette</h3>
                </div>
                <p class="text-dim mb-4 text-[11px]">
                    A random scene from what the members here like in common. {{ settingsText }}
                </p>
                <TogetherRouletteFilters
                    v-model:include="include"
                    v-model:exclude="exclude"
                    v-model:min-minutes="minMinutes"
                    v-model:max-minutes="maxMinutes"
                    v-model:min-rating="minRating"
                    v-model:watched="watched"
                    :tags="tags"
                />
                <p v-if="error" class="text-lava mt-3 text-[11px]">{{ error }}</p>
                <div class="mt-5 flex items-center gap-2">
                    <button
                        class="text-dim text-[11px] transition-colors hover:text-white"
                        @click="clear"
                    >
                        Clear filters
                    </button>
                    <div class="flex-1" />
                    <button
                        class="border-border text-dim rounded-lg border px-3 py-1.5 text-xs
                            transition-colors hover:text-white"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        class="bg-lava hover:bg-lava/90 flex items-center gap-1.5 rounded-lg px-3
                            py-1.5 text-xs font-medium text-white transition-colors"
                        @click="spin"
                    >
                        <Icon name="heroicons:sparkles" size="13" />
                        Spin
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
