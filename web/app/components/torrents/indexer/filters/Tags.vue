<script setup lang="ts">
// Tag chips with an input suggesting the most used tags of the index.
const props = defineProps<{
    label: string;
    values: string[];
    suggestions: { value: string; count: number }[];
    exclude?: boolean;
}>();
const emit = defineEmits<{ change: [values: string[]] }>();

const text = ref('');
const listId = useId();
const options = computed(() =>
    props.suggestions.filter((s) => !props.values.includes(s.value)).slice(0, 200),
);

function add() {
    const v = text.value.trim().toLowerCase();
    text.value = '';
    if (v && !props.values.includes(v)) emit('change', [...props.values, v]);
}
function remove(v: string) {
    emit(
        'change',
        props.values.filter((x) => x !== v),
    );
}
</script>

<template>
    <div class="space-y-1.5">
        <h3 class="text-dim text-[10px] font-semibold tracking-wide uppercase">{{ label }}</h3>
        <div v-if="values.length" class="flex flex-wrap gap-1">
            <button
                v-for="v in values"
                :key="v"
                type="button"
                class="flex items-center gap-1 rounded-full border px-2 py-px text-[11px]"
                :class="
                    exclude
                        ? 'border-lava/30 text-lava'
                        : 'border-emerald/30 bg-emerald/5 text-emerald'
                "
                :title="`Remove ${v}`"
                @click="remove(v)"
            >
                {{ v }}
                <Icon name="heroicons:x-mark" size="10" />
            </button>
        </div>
        <input
            v-model="text"
            :list="listId"
            placeholder="Add a tag"
            class="border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2 py-1
                text-xs text-white outline-none"
            @keydown.enter.prevent="add"
            @change="add"
        />
        <datalist :id="listId">
            <option v-for="s in options" :key="s.value" :value="s.value">
                {{ s.value }} ({{ s.count }})
            </option>
        </datalist>
    </div>
</template>
