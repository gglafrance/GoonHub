<script setup lang="ts">
import type { WhatsNewCategory, WhatsNewView } from '~/types/whatsNew';

// What's new page (docs/WHATS_NEW.md): every announcement and release the user may see, newest
// first, with a side navigation on large screens and a category filter. What was unread keeps
// its mark during this visit, and is marked read once shown.
const store = useWhatsNewStore();

useHead({ title: "What's new" });

definePageMeta({
    middleware: ['auth'],
});

/** Announcements shown before "Show older" */
const RECENT_ANNOUNCEMENTS = 2;

const view = ref<WhatsNewView | null>(null);
const loading = ref(true);
const error = ref('');
const category = ref<WhatsNewCategory | null>(null);
const showOlder = ref(false);

const autoOpen = computed({
    get: () => store.autoOpen,
    set: (v: boolean) => {
        store.setAutoOpen(v).catch(() => {
            error.value = 'Failed to save the setting';
        });
    },
});

const releases = computed(() => filterReleases(view.value?.releases ?? [], category.value));
const counts = computed(() => {
    const total: Record<WhatsNewCategory, number> = { new: 0, improved: 0, fixed: 0 };
    for (const r of view.value?.releases ?? []) {
        const c = categoryCounts(r);
        total.new += c.new;
        total.improved += c.improved;
        total.fixed += c.fixed;
    }
    return total;
});
const announcements = computed(() => (category.value ? [] : (view.value?.announcements ?? [])));
const visibleAnnouncements = computed(() =>
    showOlder.value ? announcements.value : announcements.value.slice(0, RECENT_ANNOUNCEMENTS),
);
const olderCount = computed(() => announcements.value.length - visibleAnnouncements.value.length);

async function load(markRead: boolean) {
    error.value = '';
    try {
        const next = await store.load();
        // keep the marks of this visit: an item read meanwhile stays marked as new here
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
    <div class="mx-auto max-w-6xl px-4 py-6 sm:px-6">
        <!-- Hero -->
        <div
            class="border-border from-lava/8 relative mb-6 overflow-hidden rounded-2xl border
                bg-linear-to-br via-transparent to-transparent px-5 py-5 sm:px-6"
        >
            <div class="flex flex-wrap items-center justify-between gap-4">
                <div class="flex items-center gap-3">
                    <div
                        class="border-lava/25 bg-lava/10 text-lava flex h-10 w-10 items-center
                            justify-center rounded-xl border"
                    >
                        <Icon name="heroicons:sparkles" size="20" />
                    </div>
                    <div>
                        <h1 class="text-lg font-semibold text-white">What's new</h1>
                        <p class="text-dim text-xs">
                            New features, improvements and fixes, newest first
                        </p>
                    </div>
                </div>
                <label
                    class="border-border bg-void/40 text-dim flex items-center gap-2 rounded-lg
                        border px-3 py-1.5 text-[11px]"
                >
                    <UiToggle v-model="autoOpen" />
                    <span>Show the window after an update</span>
                </label>
            </div>
        </div>

        <ErrorAlert v-if="error" :message="error" class="mb-4" />

        <div v-if="loading" class="flex justify-center py-16">
            <LoadingSpinner />
        </div>

        <div v-else-if="view && isEmptyView(view)" class="text-dim py-16 text-center text-xs">
            Nothing to show yet.
        </div>

        <div v-else-if="view" class="lg:grid lg:grid-cols-[13rem_minmax(0,1fr)] lg:gap-8">
            <aside class="hidden lg:block">
                <div class="sticky top-[calc(var(--app-header-h,56px)+1.5rem)]">
                    <WhatsNewReleaseNav
                        :releases="releases"
                        :announcements="announcements.length"
                    />
                </div>
            </aside>

            <div class="min-w-0">
                <WhatsNewCategoryFilter v-model="category" :counts="counts" class="mb-6" />

                <section
                    v-if="announcements.length"
                    id="announcements"
                    class="mb-10 scroll-mt-[calc(var(--app-header-h,56px)+1rem)]"
                >
                    <h2
                        class="mb-2 flex items-center gap-1.5 text-[10px] font-semibold
                            tracking-wider text-white/45 uppercase"
                    >
                        <Icon name="heroicons:megaphone" size="12" />
                        Announcements
                    </h2>
                    <div class="space-y-2">
                        <WhatsNewAnnouncement
                            v-for="a in visibleAnnouncements"
                            :key="a.id"
                            :announcement="a"
                            show-unread
                        />
                    </div>
                    <button
                        v-if="olderCount > 0"
                        type="button"
                        class="text-dim mt-2 inline-flex items-center gap-1 text-[11px]
                            transition-colors hover:text-white"
                        @click="showOlder = true"
                    >
                        <Icon name="heroicons:chevron-down" size="12" />
                        Show {{ olderCount }} older announcement{{ olderCount === 1 ? '' : 's' }}
                    </button>
                </section>

                <div class="space-y-12">
                    <WhatsNewRelease
                        v-for="release in releases"
                        :key="release.id"
                        :release="release"
                        show-unread
                    />
                </div>
            </div>
        </div>
    </div>
</template>
