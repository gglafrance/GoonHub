<script setup lang="ts">
const homepageStore = useHomepageStore();
// The upload block needs scenes:upload
const perms = useMyPermissions();
const route = useRoute();
const router = useRouter();

useHead({ title: 'Library' });

useSeoMeta({
    title: 'Library',
    ogTitle: 'Library - GoonHub',
    description: 'Browse your personal scene library',
    ogDescription: 'Browse your personal scene library',
});

const showUpload = computed(
    () => homepageStore.config?.show_upload !== false && perms.has('scenes:upload'),
);

const queryTab = () => (typeof route.query.tab === 'string' ? route.query.tab : undefined);

onMounted(async () => {
    await homepageStore.openHomepage(queryTab());
});

// Keep the active tab in the URL (shareable, survives a reload)
const handleSelectTab = (tabId: string) => {
    router.replace({ query: { ...route.query, tab: tabId } });
};

watch(
    () => route.query.tab,
    (tab) => {
        if (typeof tab === 'string' && homepageStore.config) homepageStore.selectTab(tab);
    },
);

const handleRefreshSection = async (sectionId: string) => {
    await homepageStore.refreshSection(sectionId);
};

definePageMeta({
    middleware: ['auth'],
});
</script>

<template>
    <div
        class="min-h-[calc(100svh-var(--app-header-h)-var(--app-bottom-nav-h))] px-4 py-4
            md:min-h-[calc(100vh-5.25rem)]"
    >
        <div class="mx-auto max-w-415">
            <!-- Upload Section -->
            <SceneUpload v-if="showUpload" />

            <!-- Loading State -->
            <div
                v-if="homepageStore.isLoading && !homepageStore.config"
                class="mt-8 flex h-64 items-center justify-center"
            >
                <LoadingSpinner label="Loading homepage..." />
            </div>

            <!-- Error State -->
            <div
                v-else-if="homepageStore.error"
                class="border-lava/20 bg-lava/5 text-lava mt-8 rounded-lg border px-4 py-3 text-sm"
            >
                {{ homepageStore.error }}
            </div>

            <!-- Dynamic Sections -->
            <div v-else :class="{ 'mt-5 sm:mt-8': showUpload }">
                <HomepageTabBar
                    :tabs="homepageStore.tabs"
                    :active-id="homepageStore.activeTab?.id ?? null"
                    @select="handleSelectTab"
                />

                <HomepageSection
                    v-for="section in homepageStore.enabledSections"
                    :key="section.id"
                    :section="section"
                    :data="homepageStore.getSectionData(section.id)"
                    @refresh="handleRefreshSection"
                />

                <!-- Empty State -->
                <div
                    v-if="homepageStore.enabledSections.length === 0 && homepageStore.config"
                    class="border-border flex h-64 flex-col items-center justify-center rounded-xl
                        border border-dashed text-center"
                >
                    <div
                        class="bg-panel border-border flex h-10 w-10 items-center justify-center
                            rounded-lg border"
                    >
                        <Icon name="heroicons:squares-2x2" size="20" class="text-dim" />
                    </div>
                    <p class="text-muted mt-3 text-sm">No sections configured</p>
                    <p class="text-dim mt-1 text-xs">
                        Go to
                        <NuxtLink to="/settings?tab=homepage" class="text-lava hover:underline">
                            Settings
                        </NuxtLink>
                        to customize your homepage
                    </p>
                </div>
            </div>
        </div>
    </div>
</template>
