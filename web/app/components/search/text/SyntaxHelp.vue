<script setup lang="ts">
// "?" next to the text options: the modes and the optional inline syntax, with examples
const open = ref(false);
const root = ref<HTMLElement | null>(null);
const perms = useMyPermissions();

const syntax = computed(() => [
    { code: '"big party"', text: 'These words together, in this order' },
    { code: '-trailer', text: 'Leave out videos with this word (or -"a phrase")' },
    { code: 'title:"[MEN]"', text: 'Only in the title. Also desc:, actor:, tag:, studio:' },
    ...(perms.has('files:view_paths')
        ? [{ code: 'file:1080p', text: 'Only in the file name and path' }]
        : []),
    { code: 'blonde OR brunette', text: 'Either one (OR in capitals, between two words)' },
]);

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
            class="border-border bg-surface text-dim flex h-7 w-7 items-center justify-center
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
                    <dd class="text-dim leading-snug">
                        {{ mode.description }}
                        <span class="text-white/50">E.g. {{ mode.example }}</span>
                    </dd>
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
                In Exact text, words typed one after the other are one text:
                <code class="text-white/80">Big Party [MEN]</code> must appear as is. Quote a text
                that starts with a dash: <code class="text-white/80">"-HD"</code>.
            </p>
        </div>
    </div>
</template>
