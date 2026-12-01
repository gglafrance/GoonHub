<script setup lang="ts">
import type { WhatsNewView } from '~/types/whatsNew';

// What's new page (docs/WHATS_NEW.md): every announcement and release the user may see, newest
// first. What was unread keeps its dot during this visit, and is marked read once shown.
const store = useWhatsNewStore();

useHead({ title: "What's new" });

definePageMeta({
    middleware: ['auth'],
});

const view = ref<WhatsNewView | null>(null);
const loading = ref(true);
const error = ref('');

const autoOpen = computed({
    get: () => store.autoOpen,
    set: (v: boolean) => {
        store.setAutoOpen(v).catch(() => {
            error.value = 'Failed to save the setting';
        });
    },
});

async function load(markRead: boolean) {
    error.value = '';
    try {
        const next = await store.load();
        // keep the dots of this visit: an item read meanwhile stays marked as new here
        const shown = new Set(view.value ? unreadKeys(view.value) : []);
        for (const a of next.announcements) a.unread ||= shown.has(a.key);
        for (const r of next.releases) for (const e of r.entries) e.unread ||= shown.has(e.id);
        view.value = next;
        if (markRead && next.unread > 0) await store.markAllRead();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : "Failed to load what's new";
    } finally {
        loading.value = false;
    }
}

onMounted(() => load(true));

// A new announcement (or a change on another device): reload, the visit reads it too
watch(
    () => store.version,
    () => load(true),
);
</script>

<template>
    <div class="mx-auto max-w-3xl px-4 py-6 sm:px-5">
        <div class="mb-5 flex flex-wrap items-center justify-between gap-3">
            <div class="flex items-center gap-2.5">
                <div
                    class="bg-lava/15 text-lava flex h-8 w-8 items-center justify-center
                        rounded-full shadow-[0_0_16px_rgba(255,77,77,0.25)]"
                >
                    <Icon name="heroicons:sparkles" size="18" />
                </div>
                <div>
                    <h1 class="text-lg font-semibold text-white">What's new</h1>
                    <p class="text-dim text-[11px]">Announcements and changes, newest first</p>
                </div>
            </div>
            <label class="text-dim flex items-center gap-2 text-[11px]">
                <UiToggle v-model="autoOpen" />
                <span>Open the window after an update</span>
            </label>
        </div>

        <ErrorAlert v-if="error" :message="error" class="mb-4" />

        <div v-if="loading" class="flex justify-center py-16">
            <LoadingSpinner />
        </div>

        <template v-else-if="view">
            <div v-if="isEmptyView(view)" class="text-dim py-16 text-center text-xs">
                Nothing to show yet.
            </div>

            <section v-if="view.announcements.length" class="mb-6">
                <h2 class="mb-2 text-[10px] font-semibold tracking-wider text-white/40 uppercase">
                    Announcements
                </h2>
                <div class="space-y-2">
                    <WhatsNewAnnouncement
                        v-for="a in view.announcements"
                        :key="a.id"
                        :announcement="a"
                        show-unread
                    />
                </div>
            </section>

            <div class="space-y-6">
                <WhatsNewRelease
                    v-for="release in view.releases"
                    :key="release.id"
                    :release="release"
                    show-unread
                />
            </div>
        </template>
    </div>
</template>
