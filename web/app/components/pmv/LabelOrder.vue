<script setup lang="ts">
// Labels from soft to intense, for the order by theme. Others are placed by their strength.
const model = defineModel<string[]>({ required: true });
const props = defineProps<{ suggestions: string[] }>();

const draft = ref('');
const { fetchLabelSuggestions } = useApiMarkers();
const known = ref<string[]>([]);
onMounted(async () => {
    try {
        known.value = (await fetchLabelSuggestions()).labels.map((l) => l.label);
    } catch {
        // Typing a label still works
    }
});
const choices = computed(() =>
    [...new Set([...props.suggestions, ...known.value])].filter((l) => !model.value.includes(l)),
);
const add = () => {
    const label = draft.value.trim();
    draft.value = '';
    if (label && !model.value.includes(label) && model.value.length < 50)
        model.value = [...model.value, label];
};
const move = (i: number, by: number) => {
    const list = [...model.value];
    const [label] = list.splice(i, 1);
    if (label === undefined) return;
    list.splice(i + by, 0, label);
    model.value = list;
};
const remove = (i: number) => (model.value = model.value.filter((_, k) => k !== i));
</script>

<template>
    <div class="border-border space-y-2 rounded-lg border p-3 text-xs">
        <p class="text-dim">Labels, from the softest to the most intense</p>
        <ol class="space-y-1">
            <li
                v-for="(label, i) in model"
                :key="label"
                class="bg-surface flex items-center gap-2 rounded px-2 py-1 text-white"
            >
                <span class="text-dim w-4 font-mono">{{ i + 1 }}</span>
                <span class="min-w-0 flex-1 truncate">{{ label }}</span>
                <button
                    type="button"
                    class="text-dim hover:text-white disabled:opacity-30"
                    :disabled="i === 0"
                    :aria-label="`Move ${label} up`"
                    @click="move(i, -1)"
                >
                    <Icon name="heroicons:chevron-up" size="14" />
                </button>
                <button
                    type="button"
                    class="text-dim hover:text-white disabled:opacity-30"
                    :disabled="i === model.length - 1"
                    :aria-label="`Move ${label} down`"
                    @click="move(i, 1)"
                >
                    <Icon name="heroicons:chevron-down" size="14" />
                </button>
                <button
                    type="button"
                    class="text-dim hover:text-lava"
                    :aria-label="`Remove ${label}`"
                    @click="remove(i)"
                >
                    <Icon name="heroicons:x-mark" size="14" />
                </button>
            </li>
        </ol>
        <form class="flex gap-2" @submit.prevent="add">
            <input
                v-model="draft"
                list="pmv-labels"
                placeholder="Add a label"
                maxlength="100"
                class="border-border bg-void min-w-0 flex-1 rounded-lg border px-2.5 py-1.5
                    text-white focus:outline-none"
            />
            <datalist id="pmv-labels">
                <option v-for="l in choices" :key="l" :value="l" />
            </datalist>
            <button type="submit" class="text-lava px-2" :disabled="!draft.trim()">Add</button>
        </form>
    </div>
</template>
