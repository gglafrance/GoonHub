<script setup lang="ts">
// The What's new window (docs/WHATS_NEW.md): opened on its own after an update when something is
// unread (unless the user turned that off), it lists the unread announcements, then the unread
// entries grouped by release. Closing it (Got it, the X, Esc, the backdrop or a link) marks what
// it showed as read. A bottom sheet on phones, a centred panel on larger screens.
const store = useWhatsNewStore();
const route = useRoute();

const view = computed(() => store.modalView);
const count = computed(() => (view.value ? unreadKeys(view.value).length : 0));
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
                        rounded-t-2xl border shadow-[0_-12px_40px_rgba(0,0,0,0.6)] backdrop-blur-xl
                        outline-none sm:max-h-[80vh] sm:max-w-lg sm:rounded-2xl
                        sm:shadow-[0_0_60px_rgba(255,77,77,0.08)]"
                >
                    <!-- Header -->
                    <div class="border-border flex shrink-0 items-center gap-3 border-b px-4 py-3">
                        <div
                            class="bg-lava/15 text-lava flex h-8 w-8 items-center justify-center
                                rounded-full shadow-[0_0_16px_rgba(255,77,77,0.25)]"
                        >
                            <Icon name="heroicons:sparkles" size="18" />
                        </div>
                        <div class="min-w-0 flex-1">
                            <h2 id="whats-new-title" class="text-sm font-semibold text-white">
                                What's new
                            </h2>
                            <p class="text-dim text-[11px]">
                                {{ count }} new thing{{ count === 1 ? '' : 's' }} since your last
                                visit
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
                    <div class="min-h-0 flex-1 space-y-5 overflow-y-auto overscroll-contain p-4">
                        <div v-if="view.announcements.length" class="space-y-2">
                            <WhatsNewAnnouncement
                                v-for="a in view.announcements"
                                :key="a.id"
                                :announcement="a"
                            />
                        </div>
                        <WhatsNewRelease
                            v-for="release in view.releases"
                            :key="release.id"
                            :release="release"
                            @navigate="close"
                        />
                    </div>

                    <!-- Footer -->
                    <div
                        class="border-border flex shrink-0 flex-wrap items-center gap-3 border-t
                            px-4 py-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]"
                    >
                        <label class="text-dim flex min-w-0 flex-1 items-center gap-2 text-[11px]">
                            <UiToggle v-model="autoOpen" />
                            <span>Open after an update</span>
                        </label>
                        <NuxtLink
                            to="/whats-new"
                            class="text-dim hover:text-lava text-[11px] transition-colors"
                        >
                            See all
                        </NuxtLink>
                        <button
                            type="button"
                            class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                                font-semibold text-white shadow-[0_0_14px_rgba(255,77,77,0.3)]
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
