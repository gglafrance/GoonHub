<script setup lang="ts">
// Categories per tracker, with the indexed counts. A main category with subcategories selects
// its subcategories (their ids); a category without subcategories is sent by name, which also
// matches the torrents listing it as a subcategory (docs/TRACKER_INDEX.md, "Search").
import type { TrackerCategory, TrackerFacetGroup } from '~/types/trackerIndex';

const props = defineProps<{ groups: TrackerFacetGroup[]; selected: string[] }>();
const emit = defineEmits<{ change: [values: string[]] }>();

const open = ref<Record<string, boolean>>({});
const trees = computed(() =>
    props.groups.map((g) => ({ group: g, tree: trackerCategoryTree(g.categories) })),
);

const valueOf = (c: TrackerCategory) => (c.parent ? c.id : c.name);
const countOf = (g: TrackerFacetGroup, c: TrackerCategory, subs: TrackerCategory[]) =>
    (g.counts[c.id] ?? 0) + subs.reduce((n, s) => n + (g.counts[s.id] ?? 0), 0);

function isOn(c: TrackerCategory, subs: TrackerCategory[]): boolean {
    if (subs.length) return subs.every((s) => props.selected.includes(valueOf(s)));
    return props.selected.includes(valueOf(c));
}

function toggle(c: TrackerCategory, subs: TrackerCategory[]) {
    if (!subs.length) {
        emit('change', trackerToggleValue(props.selected, valueOf(c)));
        return;
    }
    const values = subs.map(valueOf);
    const rest = props.selected.filter((v) => !values.includes(v));
    emit('change', isOn(c, subs) ? rest : [...rest, ...values]);
}
</script>

<template>
    <div class="space-y-2">
        <h3 class="text-dim text-[10px] font-semibold tracking-wide uppercase">Categories</h3>
        <div v-for="{ group, tree } in trees" :key="group.tracker" class="space-y-0.5">
            <button
                type="button"
                class="flex w-full items-center justify-between text-[11px] text-white/80
                    hover:text-white"
                @click="open = { ...open, [group.tracker]: !open[group.tracker] }"
            >
                {{ group.name }}
                <Icon
                    :name="open[group.tracker] ? 'heroicons:chevron-up' : 'heroicons:chevron-down'"
                    size="12"
                />
            </button>
            <div v-if="open[group.tracker]" class="max-h-72 space-y-0.5 overflow-y-auto pr-1">
                <template v-for="{ main, subs } in tree" :key="main.id">
                    <label class="flex cursor-pointer items-center gap-2 text-xs text-white/80">
                        <input
                            type="checkbox"
                            class="accent-lava h-3 w-3"
                            :checked="isOn(main, subs)"
                            @change="toggle(main, subs)"
                        />
                        <span class="min-w-0 flex-1 truncate">{{ main.name }}</span>
                        <span class="text-dim text-[10px] tabular-nums">
                            {{ countOf(group, main, subs) || '' }}
                        </span>
                    </label>
                    <label
                        v-for="s in subs"
                        :key="s.id"
                        class="flex cursor-pointer items-center gap-2 pl-4 text-[11px]
                            text-white/70"
                    >
                        <input
                            type="checkbox"
                            class="accent-lava h-3 w-3"
                            :checked="selected.includes(valueOf(s))"
                            @change="emit('change', trackerToggleValue(selected, valueOf(s)))"
                        />
                        <span class="min-w-0 flex-1 truncate">{{ s.name }}</span>
                        <span class="text-dim text-[10px] tabular-nums">
                            {{ group.counts[s.id] || '' }}
                        </span>
                    </label>
                </template>
            </div>
        </div>
    </div>
</template>
