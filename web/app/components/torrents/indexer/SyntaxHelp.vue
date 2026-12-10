<script setup lang="ts">
// "?" next to the tracker search box: the matching modes and the optional syntax
// (docs/TRACKER_INDEX.md, "Search").
const open = ref(false);
const root = ref<HTMLElement | null>(null);

const syntax = [
    { code: '"big party"', text: 'These words together, in this order' },
    { code: '-solo', text: 'Leave out torrents with this word (or -"a phrase")' },
    { code: 'tag:bareback', text: 'Torrents with this tag (a tag prefix in Smart)' },
    { code: 'title:"[MEN]"', text: 'Only in the title. Also desc:, studio:' },
    { code: 'bear OR otter', text: 'Either one (OR in capitals, between two words)' },
];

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
            class="border-border bg-surface text-dim flex h-7.5 w-7.5 items-center justify-center
                rounded-lg border transition-colors hover:border-white/20 hover:text-white"
            :class="{ 'text-lava border-lava/40': open }"
            title="Search tips"
            :aria-expanded="open"
            @click="open = !open"
        >
            <Icon name="heroicons:question-mark-circle" size="14" />
        </button>
        <div
            v-if="open"
            class="border-border bg-panel/95 fixed inset-x-3 z-50 mt-1 max-h-[70vh] overflow-y-auto
                rounded-xl border p-3 shadow-xl backdrop-blur-md sm:absolute sm:inset-x-auto
                sm:top-full sm:right-0 sm:w-96"
        >
            <h4 class="mb-2 text-[10px] font-semibold tracking-wide text-white uppercase">
                How words match
            </h4>
            <dl class="mb-3 space-y-1.5">
                <div v-for="mode in SEARCH_MODES" :key="mode.value" class="text-[11px]">
                    <dt class="font-medium text-white">{{ mode.label }}</dt>
                    <dd class="text-dim leading-snug">{{ mode.description }}</dd>
                </div>
            </dl>
            <h4 class="mb-2 text-[10px] font-semibold tracking-wide text-white uppercase">
                Optional syntax, in every mode
            </h4>
            <ul class="space-y-1.5">
                <li v-for="s in syntax" :key="s.code" class="text-[11px] leading-snug">
                    <code class="text-lava bg-lava/10 rounded px-1">{{ s.code }}</code>
                    <span class="text-dim ml-1.5">{{ s.text }}</span>
                </li>
            </ul>
            <p class="text-dim mt-3 text-[11px] leading-snug">
                Live search sends the plain words to the tracker; the other conditions and the
                filters are applied to its results. gay-torrents.net only searches words of 4
                letters or more.
            </p>
        </div>
    </div>
</template>
