<script setup lang="ts">
import type { SearchField } from '~/utils/searchText';

// "Search in": the fields the words are searched in ([] = all). The file field needs
// files:view_paths (the server ignores it otherwise).
const searchStore = useSearchContext();
const perms = useMyPermissions();

const open = ref(false);
const root = ref<HTMLElement | null>(null);

const fields = computed(() =>
    SEARCH_FIELDS.filter((f) => f.value !== 'file' || perms.has('files:view_paths')),
);
// (a file field from an old link is not searched without the permission: not shown either)
const label = computed(() =>
    searchInLabel(normalizeSearchIn(searchStore.searchIn, perms.has('files:view_paths'))),
);
const isAll = computed(() => searchStore.searchIn.length === 0);

const toggle = (field: SearchField) => {
    const current = new Set<string>(searchStore.searchIn);
    if (current.has(field)) current.delete(field);
    else current.add(field);
    searchStore.searchIn = normalizeSearchIn([...current], perms.has('files:view_paths'));
};

const onClickOutside = (e: MouseEvent) => {
    if (root.value && !root.value.contains(e.target as Node)) open.value = false;
};
onMounted(() => document.addEventListener('click', onClickOutside));
onUnmounted(() => document.removeEventListener('click', onClickOutside));
</script>

<template>
    <div ref="root" class="relative">
        <button
            type="button"
            class="border-border bg-surface flex h-7 items-center gap-1 rounded-lg border px-2
                text-[11px] transition-colors hover:border-white/20"
            :class="isAll ? 'text-dim' : 'border-lava/40 text-lava'"
            :aria-expanded="open"
            title="Fields the words are searched in"
            @click="open = !open"
        >
            <span class="hidden sm:inline">In:</span>
            <span class="font-medium whitespace-nowrap">{{ label }}</span>
            <Icon
                name="heroicons:chevron-down"
                size="12"
                class="transition-transform"
                :class="{ 'rotate-180': open }"
            />
        </button>

        <div
            v-if="open"
            class="border-border bg-panel absolute top-full left-0 z-50 mt-1 w-48 overflow-hidden
                rounded-lg border py-1 shadow-lg"
        >
            <button
                type="button"
                class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs
                    transition-colors hover:bg-white/5"
                @click.stop="searchStore.searchIn = []"
            >
                <Icon name="heroicons:check" size="12" :class="isAll ? 'text-lava' : 'opacity-0'" />
                <span :class="isAll ? 'text-white' : 'text-white/70'">All fields</span>
            </button>
            <div class="border-border my-1 border-t" />
            <button
                v-for="f in fields"
                :key="f.value"
                type="button"
                class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-xs
                    transition-colors hover:bg-white/5"
                @click.stop="toggle(f.value)"
            >
                <span
                    class="flex h-3.5 w-3.5 shrink-0 items-center justify-center rounded border"
                    :class="
                        searchStore.searchIn.includes(f.value)
                            ? 'bg-lava border-lava'
                            : 'border-white/20'
                    "
                >
                    <Icon
                        v-if="searchStore.searchIn.includes(f.value)"
                        name="heroicons:check"
                        size="10"
                        class="text-white"
                    />
                </span>
                <span
                    :class="searchStore.searchIn.includes(f.value) ? 'text-white' : 'text-white/70'"
                >
                    {{ f.label }}
                </span>
            </button>
        </div>
    </div>
</template>
