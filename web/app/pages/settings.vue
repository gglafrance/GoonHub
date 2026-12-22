<script setup lang="ts">
// Settings (docs/SETTINGS.md): one sidebar with every section, the pages of the section as tabs,
// one save bar for all of them. On phones, /settings is the list of the sections and a page
// takes the whole screen.
definePageMeta({ middleware: ['auth'] });
useHead({ title: 'Settings' });
useSeoMeta({
    title: 'Settings',
    ogTitle: 'Settings - GoonHub',
    description: 'Configure your GoonHub preferences',
    ogDescription: 'Configure your GoonHub preferences',
});

// Settings loaded this long ago are taken as fresh when the page opens
const SETTINGS_FRESH_MS = 2000;
// How long a page may take to load before the search gives up on showing one of its settings
const JUMP_TIMEOUT_MS = 6000;

const settingsStore = useSettingsStore();
const perms = useMyPermissions();
const route = useRoute();

const sections = computed(() => visibleSettingsSections(perms.has));
const found = computed(() => findSettingsPage(sections.value, route.query));
const current = computed<SettingsLocation>(
    () => found.value ?? { section: sections.value[0]!, page: sections.value[0]!.pages[0]! },
);
const pageKey = computed(() => settingsPageKey(current.value.page));

const forms = provideSettingsForms();
const draftForm: SettingsForm = {
    dirty: () => settingsStore.hasUnsavedChanges,
    save: () => settingsStore.saveDraft(),
    discard: () => settingsStore.discardDraft(),
    keep: true,
};
forms.register(draftForm);

onMounted(() => {
    if (Date.now() - settingsStore.loadedAt > SETTINGS_FRESH_MS) settingsStore.loadSettings();
});

// --- Setting opened from the search ---
const content = ref<HTMLElement | null>(null);
let jump = 0;
async function showSetting() {
    const anchor = String(route.query.setting ?? '');
    const id = ++jump;
    if (!anchor) return;
    const until = Date.now() + JUMP_TIMEOUT_MS;
    const selector = `[data-setting="${CSS.escape(anchor)}"]`;
    let row = content.value?.querySelector<HTMLElement>(selector);
    while (!row && Date.now() < until) {
        await new Promise((resolve) => setTimeout(resolve, 80));
        if (id !== jump) return;
        row = content.value?.querySelector<HTMLElement>(selector);
    }
    if (!row) return;
    row.scrollIntoView({ block: 'center' });
    row.classList.remove('settings-found');
    void row.offsetWidth; // restarts the animation
    row.classList.add('settings-found');
}
onMounted(showSetting);
watch(
    () => [pageKey.value, !!found.value, route.query.setting],
    async () => {
        forms.saved.value = false;
        await nextTick();
        if (route.query.setting) void showSetting();
        else window.scrollTo(0, 0);
    },
);
onBeforeUnmount(() => jump++);

// --- Unsaved changes ---
const leaving = ref<((go: boolean) => void) | null>(null);
function askToLeave(): Promise<boolean> {
    leaving.value?.(false);
    return new Promise((resolve) => {
        leaving.value = (go) => {
            leaving.value = null;
            resolve(go);
        };
    });
}
const leavingSettings = ref(false);
async function saveAndLeave() {
    if (await forms.save()) leaving.value?.(true);
}
function discardAndLeave() {
    forms.discard(!leavingSettings.value);
    leaving.value?.(true);
}
onBeforeRouteLeave((to) => {
    leavingSettings.value = true;
    // Signed out: nothing can be saved any more
    return to.path === '/login' || !forms.dirty.value || askToLeave();
});
onBeforeRouteUpdate((to) => {
    const next = findSettingsPage(sections.value, to.query)?.page;
    if (!forms.dirtyHere.value || !next || settingsPageKey(next) === pageKey.value) return true;
    leavingSettings.value = false;
    return askToLeave();
});

function onKey(e: KeyboardEvent) {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === 's') {
        e.preventDefault();
        if (forms.dirty.value && !leaving.value) void forms.save();
    }
}
function onUnload(e: BeforeUnloadEvent) {
    if (forms.dirty.value) e.preventDefault();
}
onMounted(() => {
    window.addEventListener('keydown', onKey);
    window.addEventListener('beforeunload', onUnload);
});
onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKey);
    window.removeEventListener('beforeunload', onUnload);
});
</script>

<template>
    <div class="settings-page mx-auto flex max-w-[1360px] px-4 sm:px-6 lg:gap-10 xl:gap-14">
        <aside
            class="max-lg:w-full max-lg:pt-5 lg:sticky lg:top-[var(--app-header-h)] lg:flex
                lg:h-[calc(100dvh-var(--app-header-h))] lg:w-56 lg:shrink-0 lg:flex-col lg:pt-8"
            :class="{ 'max-lg:hidden': found }"
        >
            <h1 class="mb-4 text-2xl font-semibold text-white lg:hidden">Settings</h1>
            <SettingsShellNav
                :sections="sections"
                :active="found || !route.query.tab ? current.section.id : undefined"
                @navigate="nextTick(showSetting)"
            />
        </aside>

        <main
            ref="content"
            class="min-w-0 flex-1 pt-5 pb-28 lg:pt-8"
            :class="{ 'max-lg:hidden': !found }"
        >
            <NuxtLink
                to="/settings"
                class="text-dim mb-3 -ml-1 inline-flex h-9 items-center gap-1 text-sm
                    hover:text-white lg:hidden"
            >
                <Icon name="heroicons:chevron-left" size="16" />
                Settings
            </NuxtLink>
            <header :class="current.section.pages.length > 1 ? 'mb-7' : 'mb-6'">
                <h1 class="text-2xl font-semibold tracking-tight text-white">
                    {{ current.section.label }}
                </h1>
                <SettingsShellTabs
                    v-if="current.section.pages.length > 1"
                    :section="current.section"
                    :page="current.page"
                    class="mt-3"
                />
                <p
                    class="text-dim text-sm"
                    :class="current.section.pages.length > 1 ? 'mt-4' : 'mt-1'"
                >
                    {{ current.page.description }}
                </p>
            </header>
            <SettingsShellPanel
                :key="pageKey"
                :page="pageKey"
                class="settings-content"
                :class="{ 'max-w-[760px]': !current.page.wide }"
            />
        </main>

        <SettingsShellSaveBar
            :dirty="forms.dirty.value"
            :saving="forms.saving.value"
            :saved="forms.saved.value"
            :invalid="forms.invalid.value"
            :error="forms.error.value"
            @save="forms.save()"
            @discard="forms.discard()"
        />
        <SettingsShellLeaveModal
            v-if="leaving"
            :saving="forms.saving.value"
            :invalid="forms.invalid.value"
            :error="forms.error.value"
            @stay="leaving(false)"
            @discard="discardAndLeave"
            @save="saveAndLeave"
        />
    </div>
</template>
