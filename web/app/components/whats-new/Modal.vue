<script setup lang="ts">
// The What's new window (docs/WHATS_NEW.md): opened on its own after an update when something is
// unread (unless the user turned that off), it lists the unread announcements, then the unread
// entries grouped by release then by category (compact rows). Closing it (Got it, the X, Esc, the backdrop or a link) marks what
// it showed as read. A bottom sheet on phones, a centred panel on larger screens.
const store = useWhatsNewStore();
const route = useRoute();

const view = computed(() => store.modalView);
const count = computed(() => (view.value ? unreadKeys(view.value).length : 0));
// One release in the window (the usual case): its title goes in the header
const single = computed(() =>
    view.value && view.value.releases.length === 1 && !view.value.announcements.length
        ? view.value.releases[0]
        : null,
);
const autoOpen = computed({
    get: () => store.autoOpen,
    set: (v: boolean) => {
        store.setAutoOpen(v).catch(() => {
            // the toggle goes back; nothing else to do
        });
    },
});

const panelRef = ref<HTMLElement | null>(null);

function close() {
    if (store.modalOpen) store.closeWindow();
}

function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape' && store.modalOpen) {
        e.stopPropagation();
        close();
    }
}

watch(
    () => store.modalOpen,
    async (open) => {
        document.body.style.overflow = open ? 'hidden' : '';
        if (open) {
            await nextTick();
            panelRef.value?.focus({ preventScroll: true });
        }
    },
);

// Another page opened (a link of an entry): the window has done its job. Only the path counts:
// list pages rewrite their query on their own (list state in the URL).
watch(
    () => route.path,
    () => close(),
);

onMounted(() => document.addEventListener('keydown', onKeydown));
onBeforeUnmount(() => {
    document.removeEventListener('keydown', onKeydown);
    document.body.style.overflow = '';
});
</script>

<template>
    <Teleport to="body">
        <Transition
            enter-active-class="transition-opacity duration-200"
            enter-from-class="opacity-0"
            leave-active-class="transition-opacity duration-150"
            leave-to-class="opacity-0"
        >
            <div
                v-if="store.modalOpen && view"
                class="fixed inset-0 z-[60] flex items-end justify-center bg-black/70
                    backdrop-blur-sm sm:items-center sm:p-4"
                @click.self="close"
            >
                <div
                    ref="panelRef"
                    role="dialog"
                    aria-modal="true"
                    aria-labelledby="whats-new-title"
                    tabindex="-1"
                    class="border-border bg-panel/95 flex max-h-[88dvh] w-full flex-col
                        overflow-hidden rounded-t-2xl border shadow-[0_-12px_40px_rgba(0,0,0,0.6)]
                        backdrop-blur-xl outline-none sm:max-h-[82vh] sm:max-w-2xl sm:rounded-2xl
                        sm:shadow-[0_0_60px_color-mix(in_srgb,var(--color-lava)_8%,transparent)]"
                >
                    <!-- Header -->
                    <div
                        class="border-border from-lava/8 flex shrink-0 items-center gap-3 border-b
                            bg-linear-to-br via-transparent to-transparent px-5 py-4"
                    >
                        <div
                            class="border-lava/25 bg-lava/10 text-lava flex h-10 w-10 shrink-0
                                items-center justify-center rounded-xl border"
                        >
                            <Icon name="heroicons:sparkles" size="20" />
                        </div>
                        <div class="min-w-0 flex-1">
                            <h2 id="whats-new-title" class="text-base font-semibold text-white">
                                What's new
                            </h2>
                            <p class="text-dim truncate text-[11px]">
                                <template v-if="single">
                                    {{ single.title }} ·
                                    <UiFormattedDate :datetime="single.date" utc />
                                    ·
                                </template>
                                {{ count }} new thing{{ count === 1 ? '' : 's' }} for you
                            </p>
                        </div>
                        <button
                            type="button"
                            class="text-dim flex h-8 w-8 items-center justify-center rounded-md
                                transition-colors hover:bg-white/5 hover:text-white"
                            aria-label="Close"
                            @click="close"
                        >
                            <Icon name="heroicons:x-mark" size="18" />
                        </button>
                    </div>

                    <!-- Content -->
                    <div
                        class="min-h-0 flex-1 space-y-6 overflow-y-auto overscroll-contain px-5
                            py-4"
                    >
                        <div v-if="view.announcements.length" class="space-y-2">
                            <WhatsNewAnnouncement
                                v-for="a in view.announcements"
                                :key="a.id"
                                :announcement="a"
                            />
                        </div>
                        <template v-if="single">
                            <WhatsNewCategoryGroup
                                v-for="g in groupByCategory(single.entries)"
                                :key="g.category"
                                :category="g.category"
                                :entries="g.entries"
                                @navigate="close"
                            />
                        </template>
                        <WhatsNewRelease
                            v-for="release in single ? [] : view.releases"
                            :key="release.id"
                            :release="release"
                            compact
                            @navigate="close"
                        />
                    </div>

                    <!-- Footer -->
                    <div
                        class="border-border bg-void/40 flex shrink-0 flex-wrap items-center gap-3
                            border-t px-5 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]"
                    >
                        <label class="text-dim flex min-w-0 flex-1 items-center gap-2 text-[11px]">
                            <UiToggle v-model="autoOpen" />
                            <span>Open after an update</span>
                        </label>
                        <NuxtLink
                            to="/whats-new"
                            class="text-dim inline-flex items-center gap-1 text-[11px]
                                transition-colors hover:text-white"
                        >
                            All changes
                            <Icon name="heroicons:arrow-right" size="12" />
                        </NuxtLink>
                        <button
                            type="button"
                            class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                                font-semibold text-white
                                shadow-[0_0_14px_color-mix(in_srgb,var(--color-lava)_30%,transparent)]
                                transition-colors"
                            @click="close"
                        >
                            Got it
                        </button>
                    </div>
                </div>
            </div>
        </Transition>
    </Teleport>
</template>
