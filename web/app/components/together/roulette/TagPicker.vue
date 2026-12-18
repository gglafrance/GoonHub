<script setup lang="ts">
import type { Tag } from '~/types/tag';
import type { RouletteTagRef } from '~/types/together';

// Tags of a roulette filter: chips, and a search field suggesting the matching tags (the tags
// of the other list are not offered).
const props = defineProps<{
    label: string;
    tags: Tag[];
    taken: number[];
    max: number;
    placeholder?: string;
}>();

const model = defineModel<RouletteTagRef[]>({ required: true });

const query = ref('');
const open = ref(false);

const matches = computed(() => {
    const q = query.value.trim().toLowerCase();
    const chosen = new Set([...model.value.map((t) => t.id), ...props.taken]);
    return props.tags
        .filter((t) => !chosen.has(t.id) && (!q || t.name.toLowerCase().includes(q)))
        .slice(0, 8);
});
const full = computed(() => model.value.length >= props.max);

const add = (tag: Tag) => {
    if (full.value) return;
    model.value = [...model.value, { id: tag.id, name: tag.name }];
    query.value = '';
};
const remove = (id: number) => {
    model.value = model.value.filter((t) => t.id !== id);
};
const addFirst = () => {
    const first = matches.value[0];
    if (first) add(first);
};
// Let a click on a suggestion land before the list closes
const close = () => setTimeout(() => (open.value = false), 120);
</script>

<template>
    <div>
        <label class="text-dim mb-1 block text-[11px] font-medium">{{ label }}</label>
        <div
            class="border-border bg-surface focus-within:border-lava/40 relative flex flex-wrap
                items-center gap-1 rounded-lg border px-2 py-1.5"
        >
            <span
                v-for="t in model"
                :key="t.id"
                class="flex items-center gap-1 rounded-full border border-white/10 bg-white/5 py-px
                    pr-1 pl-2 text-[11px] text-white"
            >
                {{ t.name }}
                <button
                    class="text-dim hover:text-lava flex h-4 w-4 items-center justify-center"
                    :title="`Remove ${t.name}`"
                    @click="remove(t.id)"
                >
                    <Icon name="heroicons:x-mark" size="10" />
                </button>
            </span>
            <input
                v-model="query"
                type="text"
                :disabled="full"
                :placeholder="full ? `At most ${max}` : (placeholder ?? 'Search tags')"
                class="min-w-24 flex-1 bg-transparent text-xs text-white placeholder:text-white/30
                    focus:outline-none disabled:cursor-not-allowed"
                @focus="open = true"
                @blur="close"
                @keydown.enter.prevent="addFirst"
                @keydown.esc.stop="open = false"
            />
            <div
                v-if="open && !full && matches.length"
                class="border-border bg-panel/95 absolute top-full right-0 left-0 z-10 mt-1 max-h-48
                    overflow-y-auto rounded-lg border py-1 shadow-2xl backdrop-blur-md"
            >
                <button
                    v-for="t in matches"
                    :key="t.id"
                    class="block w-full truncate px-3 py-1 text-left text-xs text-white
                        transition-colors hover:bg-white/5"
                    @mousedown.prevent="add(t)"
                >
                    {{ t.name }}
                </button>
            </div>
        </div>
    </div>
</template>
