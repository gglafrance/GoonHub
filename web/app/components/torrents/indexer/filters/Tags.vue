<script setup lang="ts">
// Tag chips with a compact suggestion list of the most used tags of the index (typed text
// filters it; arrows, Enter and Escape work; Enter on free text adds it as typed).
const props = defineProps<{
    label: string;
    values: string[];
    suggestions: { value: string; count: number }[];
    exclude?: boolean;
}>();
const emit = defineEmits<{ change: [values: string[]] }>();

const MAX_SHOWN = 40;
const text = ref('');
const open = ref(false);
const active = ref(-1);
const listId = useId();
const listEl = ref<HTMLElement | null>(null);

const options = computed(() => {
    const q = text.value.trim().toLowerCase();
    const free = props.suggestions.filter((s) => !props.values.includes(s.value));
    if (!q) return free.slice(0, MAX_SHOWN);
    const starts = free.filter((s) => s.value.startsWith(q));
    const contains = free.filter((s) => !s.value.startsWith(q) && s.value.includes(q));
    return [...starts, ...contains].slice(0, MAX_SHOWN);
});

watch(options, () => (active.value = -1));

function add(value?: string) {
    const v = (value ?? text.value).trim().toLowerCase();
    text.value = '';
    active.value = -1;
    if (v && !props.values.includes(v)) emit('change', [...props.values, v]);
}
function remove(v: string) {
    emit(
        'change',
        props.values.filter((x) => x !== v),
    );
}

function move(d: number) {
    open.value = true;
    const n = options.value.length;
    if (!n) return;
    active.value = (active.value + d + n) % n;
    nextTick(() => {
        listEl.value
            ?.querySelector<HTMLElement>(`[data-index="${active.value}"]`)
            ?.scrollIntoView({ block: 'nearest' });
    });
}

function onEnter() {
    const pick = options.value[active.value];
    add(pick ? pick.value : undefined);
}

function onBlur() {
    // let a click on an option land first
    setTimeout(() => (open.value = false), 120);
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
        <div class="relative">
            <input
                v-model="text"
                role="combobox"
                :aria-expanded="open && options.length > 0"
                :aria-controls="listId"
                aria-autocomplete="list"
                placeholder="Add a tag"
                class="border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2
                    py-1 text-xs text-white outline-none"
                @focus="open = true"
                @input="open = true"
                @blur="onBlur"
                @keydown.down.prevent="move(1)"
                @keydown.up.prevent="move(-1)"
                @keydown.enter.prevent="onEnter"
                @keydown.esc="open = false"
            />
            <ul
                v-if="open && options.length"
                :id="listId"
                ref="listEl"
                role="listbox"
                class="border-border bg-panel absolute inset-x-0 top-full z-30 mt-1 max-h-52
                    overflow-y-auto rounded-md border py-0.5 shadow-xl shadow-black/40"
            >
                <li
                    v-for="(s, i) in options"
                    :key="s.value"
                    :data-index="i"
                    role="option"
                    :aria-selected="i === active"
                    class="flex cursor-pointer items-center justify-between gap-2 px-2 py-0.5
                        text-[11px]"
                    :class="i === active ? 'bg-lava/15 text-white' : 'text-muted hover:bg-white/5'"
                    @mousedown.prevent="add(s.value)"
                    @mouseenter="active = i"
                >
                    <span class="truncate">{{ s.value }}</span>
                    <span class="text-dim shrink-0 tabular-nums">{{ s.count }}</span>
                </li>
            </ul>
        </div>
    </div>
</template>
