<script setup lang="ts">
const settingsStore = useSettingsStore();
// settings loaded this long ago are taken as fresh when the page opens
const SETTINGS_FRESH_MS = 2000;
const perms = useMyPermissions();
const route = useRoute();
const router = useRouter();

useHead({ title: 'Settings' });

useSeoMeta({
    title: 'Settings',
    ogTitle: 'Settings - GoonHub',
    description: 'Configure your GoonHub preferences',
    ogDescription: 'Configure your GoonHub preferences',
});

const destinations = computed(() => settingsDestinations(perms.has));
type Entry = (typeof destinations.value)[number];
const spaces = computed(() =>
    Array.from(new Set(destinations.value.map((e) => e.space))).sort(
        (a, b) => Object.keys(SETTINGS_SPACES).indexOf(a) - Object.keys(SETTINGS_SPACES).indexOf(b),
    ),
);
const active = computed(() => {
    const { tab, subtab, scope } = route.query;
    const list = destinations.value.filter((e) => e.tab === tab);
    return (
        list.find((e) => e.sub === subtab && (!scope || scope === e.space)) ??
        list.find((e) => e.space === scope) ??
        list.find((e) => e.sub === subtab) ??
        list[0] ??
        destinations.value[0]!
    );
});
const activeTab = computed(() => active.value.tab);
const activeSubTab = computed(() => active.value.sub);
const search = ref('');
const mobileOpen = ref(false);
const main = ref<HTMLElement | null>(null);
const matches = computed(() => {
    const q = search.value.trim().toLowerCase();
    return destinations.value.filter((e) =>
        q
            ? q
                  .split(/\s+/)
                  .every((word) =>
                      [SETTINGS_SPACES[e.space], e.group, e.label, e.keywords]
                          .join(' ')
                          .toLowerCase()
                          .includes(word),
                  )
            : e.space === active.value.space,
    );
});
const groups = computed(() =>
    Array.from(new Set(matches.value.map((e) => e.group))).map((group) => ({
        group,
        links: matches.value.filter((e) => e.group === group),
    })),
);
function openEntry(entry?: Entry) {
    if (!entry) return;
    if (active.value.to === entry.to) {
        mobileOpen.value = false;
        search.value = '';
        return;
    }
    router.push(entry.to);
}
watch(
    () => active.value.to,
    () => {
        search.value = '';
        mobileOpen.value = false;
        saveMessage.value = '';
        saveError.value = '';
        if (main.value) main.value.scrollTop = 0;
    },
);
onMounted(() => {
    if (Date.now() - settingsStore.loadedAt > SETTINGS_FRESH_MS) settingsStore.loadSettings();
});
const isSaving = ref(false);
const saveMessage = ref('');
const saveError = ref('');

const settingsAppRef = ref<{
    hasUnsavedAppSettings: boolean;
    saveAppSettings: () => Promise<void>;
} | null>(null);

const personal = computed(() => active.value.space === 'personal');
const dirty = computed(() =>
    personal.value ? settingsStore.hasUnsavedChanges : settingsAppRef.value?.hasUnsavedAppSettings,
);
const resetKey = ref(0);
function discard() {
    if (personal.value) settingsStore.discardDraft();
    else resetKey.value++;
    saveError.value = '';
}
function confirmLeave() {
    if (isSaving.value) return false;
    return (
        !settingsAppRef.value?.hasUnsavedAppSettings ||
        window.confirm('Discard unsaved instance changes?')
    );
}
onBeforeRouteLeave(confirmLeave);
onBeforeRouteUpdate((to, from) => {
    if (to.query.tab !== from.query.tab || to.query.subtab !== from.query.subtab)
        return confirmLeave();
});
async function handleGlobalSave() {
    saveMessage.value = '';
    saveError.value = '';
    isSaving.value = true;
    try {
        if (personal.value) await settingsStore.saveDraft();
        else if (settingsAppRef.value?.hasUnsavedAppSettings) {
            await settingsAppRef.value.saveAppSettings();
        }
        saveMessage.value = 'Settings saved successfully';
        setTimeout(() => {
            saveMessage.value = '';
        }, 3000);
    } catch (e: unknown) {
        saveError.value = e instanceof Error ? e.message : 'Failed to save settings';
    } finally {
        isSaving.value = false;
    }
}

definePageMeta({ middleware: ['auth'] });
</script>
<template>
    <div
        class="mx-auto flex h-[calc(100dvh-var(--app-header-h)-var(--app-bottom-nav-h))]
            max-w-[1500px] flex-col overflow-hidden lg:flex-row"
    >
        <button
            class="border-border flex items-center justify-between border-b p-4 text-sm lg:hidden"
            :aria-expanded="mobileOpen"
            @click="mobileOpen = !mobileOpen"
        >
            <span>{{ SETTINGS_SPACES[active.space] }} / {{ active.label }}</span>
            <Icon :name="mobileOpen ? 'heroicons:x-mark' : 'heroicons:chevron-down'" size="18" />
        </button>
        <aside
            class="border-border bg-surface/40 min-h-0 flex-col border-r lg:flex lg:w-80
                lg:shrink-0"
            :class="mobileOpen ? 'flex flex-1 lg:flex-none' : 'hidden'"
        >
            <div class="space-y-4 p-4">
                <h1 class="hidden text-xl font-bold text-white lg:block">Settings</h1>
                <div v-if="spaces.length > 1" class="flex rounded-xl bg-black/40 p-1">
                    <button
                        v-for="space in spaces"
                        :key="space"
                        class="flex-1 rounded-lg py-2 text-xs font-semibold transition-colors"
                        :aria-pressed="active.space === space"
                        :class="
                            active.space === space
                                ? 'bg-lava text-white'
                                : 'text-dim hover:text-white'
                        "
                        @click="openEntry(destinations.find((e) => e.space === space))"
                    >
                        {{ SETTINGS_SPACES[space] }}
                    </button>
                </div>
                <label
                    class="border-border text-dim focus-within:border-lava flex items-center gap-2
                        rounded-xl border px-3"
                >
                    <Icon name="heroicons:magnifying-glass" size="16" />
                    <input
                        v-model="search"
                        type="search"
                        class="min-w-0 flex-1 bg-transparent py-2.5 text-sm text-white outline-none"
                        placeholder="Search all settings"
                        aria-label="Search all settings"
                        @keydown.esc="search = ''"
                        @keydown.enter="openEntry(matches[0])"
                    />
                </label>
            </div>
            <nav aria-label="Settings" class="min-h-0 flex-1 space-y-5 overflow-y-auto px-4 pb-8">
                <p v-if="!groups.length" class="text-dim text-sm">No matching settings</p>
                <section v-for="section in groups" :key="section.group">
                    <h2
                        class="text-dim mb-1 px-3 text-[11px] font-semibold tracking-widest
                            uppercase"
                    >
                        {{ section.group }}
                    </h2>
                    <NuxtLink
                        v-for="link in section.links"
                        :key="link.to"
                        :to="link.to"
                        :aria-current="active.to === link.to ? 'page' : undefined"
                        class="flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm
                            transition-colors"
                        :class="
                            active.to === link.to
                                ? 'bg-lava/15 text-lava font-semibold'
                                : 'text-white/75 hover:bg-white/5 hover:text-white'
                        "
                        @click="
                            mobileOpen = false;
                            search = '';
                        "
                    >
                        <Icon :name="link.icon" size="17" /><span
                            ><small v-if="search.trim()" class="text-dim block">{{
                                SETTINGS_SPACES[link.space]
                            }}</small
                            >{{ link.label }}</span
                        >
                    </NuxtLink>
                </section>
            </nav>
        </aside>
        <main
            ref="main"
            :class="{ 'hidden lg:block': mobileOpen }"
            class="min-w-0 flex-1 overflow-y-auto p-4 sm:p-6 lg:p-10"
        >
            <div
                class="mx-auto"
                :class="
                    ['trash', 'audit', 'users', 'jobs'].includes(activeTab)
                        ? 'max-w-6xl'
                        : 'max-w-3xl'
                "
            >
                <header class="mb-6">
                    <p class="text-lava mb-2 text-xs font-semibold">
                        {{ SETTINGS_SPACES[active.space] }} / {{ active.group }}
                    </p>
                    <h2 class="text-2xl font-bold tracking-tight text-white">{{ active.label }}</h2>
                    <p class="text-dim mt-1 text-sm">
                        {{
                            personal
                                ? 'Only your account'
                                : active.space === 'operations'
                                  ? 'Instance activity and maintenance'
                                  : activeTab === 'appearance'
                                    ? 'Applies to people using the default. Personal choices are preserved.'
                                    : 'Shared instance settings'
                        }}
                    </p>
                </header>
                <div
                    v-if="dirty"
                    class="bg-surface/95 border-border sticky top-0 z-30 mb-5 flex flex-wrap
                        items-center justify-end gap-3 rounded-xl border p-3 text-xs shadow-lg
                        backdrop-blur-xl"
                >
                    <span class="mr-auto">Unsaved changes</span>
                    <button :disabled="isSaving" class="text-dim hover:text-white" @click="discard">
                        Discard
                    </button>
                    <button
                        :disabled="isSaving"
                        class="bg-lava rounded-lg px-4 py-2 font-semibold text-white"
                        @click="handleGlobalSave"
                    >
                        {{
                            isSaving
                                ? 'Saving�'
                                : personal
                                  ? 'Save my changes'
                                  : 'Save instance changes'
                        }}
                    </button>
                </div>
                <p
                    v-if="saveError || saveMessage"
                    role="status"
                    class="mb-4 text-sm"
                    :class="saveError ? 'text-lava' : 'text-emerald'"
                >
                    {{ saveError || saveMessage }}
                </p>
                <div :key="active.to + resetKey">
                    <SettingsAccount v-if="activeTab === 'account'" />
                    <SettingsPrivacy v-if="activeTab === 'privacy'" />
                    <SettingsPlayer v-if="activeTab === 'player'" />
                    <SettingsApp
                        v-if="activeTab === 'app'"
                        ref="settingsAppRef"
                        :active-sub-tab="activeSubTab"
                    />
                    <SettingsAppearance
                        :instance="active.space === 'instance'"
                        v-if="activeTab === 'appearance'"
                    />
                    <SettingsHomepage v-if="activeTab === 'homepage'" />
                    <SettingsNavigation v-if="activeTab === 'navigation'" />
                    <SettingsTags
                        :instance="active.space === 'instance'"
                        v-if="activeTab === 'tags'"
                    />
                    <SettingsMarkerLabels v-if="activeTab === 'marker-labels'" />
                    <SettingsParsingRules v-if="activeTab === 'parsing-rules'" />
                    <SettingsUsers :section="activeSubTab" v-if="activeTab === 'users'" />
                    <SettingsJobs v-if="activeTab === 'jobs'" :active-sub-tab="activeSubTab" />
                    <SettingsStorage v-if="activeTab === 'storage'" />
                    <SettingsWorkers v-if="activeTab === 'workers'" />
                    <SettingsDuplicates v-if="activeTab === 'duplicates'" />
                    <SettingsTracklists v-if="activeTab === 'tracklists'" />
                    <SettingsHealth v-if="activeTab === 'health'" />
                    <SettingsTrash v-if="activeTab === 'trash'" />
                    <SettingsEmotes v-if="activeTab === 'emotes'" />
                    <SettingsLibraryMap v-if="activeTab === 'library-map'" />
                    <SettingsTv v-if="activeTab === 'tv'" :active-sub-tab="activeSubTab" />
                    <SettingsTorrents
                        v-if="activeTab === 'torrents'"
                        :active-sub-tab="activeSubTab"
                    />
                    <SettingsAnnouncements v-if="activeTab === 'announcements'" />
                    <SettingsSwipeMatch v-if="activeTab === 'swipe-match'" ref="settingsAppRef" />
                    <SettingsAudit v-if="activeTab === 'audit'" />
                    <SettingsWebhooks v-if="activeTab === 'webhooks'" />
                    <SettingsPmv v-if="activeTab === 'pmv'" />
                    <SettingsDuels v-if="activeTab === 'duels'" />
                </div>
            </div>
        </main>
    </div>
</template>
