<script setup lang="ts">
import type { WhatsNewRelease } from '~/types/whatsNew';

// Side navigation of the What's new page (large screens): the announcements and the releases,
// the one being read highlighted (scroll spy), a click scrolls to it.
const props = defineProps<{
    releases: WhatsNewRelease[];
    announcements: number;
}>();

const ANNOUNCEMENTS_ANCHOR = 'announcements';
const active = ref('');

const items = computed(() => [
    ...(props.announcements > 0
        ? [
              {
                  id: ANNOUNCEMENTS_ANCHOR,
                  title: 'Announcements',
                  date: '',
                  count: props.announcements,
              },
          ]
        : []),
    ...props.releases.map((r) => ({
        id: releaseAnchor(r.id),
        title: r.title,
        date: r.date,
        count: r.entries.length,
    })),
]);

function go(id: string) {
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
    active.value = id;
}

let observer: IntersectionObserver | null = null;

function observe() {
    observer?.disconnect();
    // the section crossing the upper third of the viewport is the one being read
    observer = new IntersectionObserver(
        (entries) => {
            for (const e of entries) if (e.isIntersecting) active.value = e.target.id;
        },
        { rootMargin: '-20% 0px -70% 0px' },
    );
    for (const item of items.value) {
        const el = document.getElementById(item.id);
        if (el) observer.observe(el);
    }
    if (!active.value && items.value[0]) active.value = items.value[0].id;
}

watch(items, () => nextTick(observe));
onMounted(() => nextTick(observe));
onBeforeUnmount(() => observer?.disconnect());
</script>

<template>
    <nav aria-label="Releases" class="space-y-0.5">
        <p class="mb-2 px-2.5 text-[10px] font-semibold tracking-wider text-white/40 uppercase">
            On this page
        </p>
        <button
            v-for="item in items"
            :key="item.id"
            type="button"
            class="group flex w-full items-start gap-2 rounded-md border-l-2 px-2.5 py-1.5 text-left
                transition-colors"
            :class="
                active === item.id
                    ? 'border-lava bg-lava/5 text-white'
                    : 'text-dim border-transparent hover:bg-white/3 hover:text-white'
            "
            @click="go(item.id)"
        >
            <span class="min-w-0 flex-1">
                <span class="line-clamp-2 block text-xs leading-snug font-medium">{{
                    item.title
                }}</span>
                <UiFormattedDate
                    v-if="item.date"
                    :datetime="item.date"
                    utc
                    class="block font-mono text-[10px] text-white/35"
                />
            </span>
            <span class="mt-px font-mono text-[10px] text-white/30">{{ item.count }}</span>
        </button>
    </nav>
</template>
