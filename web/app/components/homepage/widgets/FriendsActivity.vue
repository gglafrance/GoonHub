<script setup lang="ts">
import type { FeedGroup } from '~/types/feed';
import type { HomepageSection, HomepageSectionData } from '~/types/homepage';

// friends_activity widget (docs/ACTIVITY_FEED.md): the latest entries of the friends activity
// feed, read from GET /social/feed (the section only says whether it is allowed), reloaded
// shortly after new activities are announced live.
const props = defineProps<{
    section: HomepageSection;
    data: HomepageSectionData<{ forbidden?: boolean }>;
}>();

const feedStore = useFeedStore();
const groups = ref<FeedGroup[]>([]);
const hasPeople = ref(true);
const loading = ref(true);
const failed = ref(false);

const forbidden = computed(() => props.data.widget?.forbidden === true);
const limit = computed(() => Math.min(Math.max(props.section.limit || FEED_WIDGET_SIZE, 1), 20));

let seq = 0;
async function load() {
    if (forbidden.value) {
        loading.value = false;
        return;
    }
    const mine = ++seq;
    try {
        const page = await useApiFeed().fetchFeed({ limit: limit.value });
        if (mine !== seq) return;
        groups.value = page.items;
        hasPeople.value = page.has_people;
        failed.value = false;
    } catch {
        if (mine === seq) failed.value = true;
    } finally {
        if (mine === seq) loading.value = false;
    }
}

let timer: ReturnType<typeof setTimeout> | null = null;
watch(
    () => feedStore.fresh,
    (n, old) => {
        if (n <= old) return;
        if (timer) clearTimeout(timer);
        timer = setTimeout(load, 2000);
    },
);
watch(limit, load);
onMounted(load);
onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
});
</script>

<template>
    <div>
        <HomepageWidgetsScenesEmpty
            v-if="forbidden"
            icon="heroicons:lock-closed"
            message="The activity feed is not available for your account."
        />
        <template v-else>
            <HomepageWidgetsScenesToolbar>
                <NuxtLink :to="FEED_PATH" class="hover:text-lava font-medium text-white">
                    Open the feed
                </NuxtLink>
            </HomepageWidgetsScenesToolbar>
            <div v-if="loading" class="flex justify-center py-8">
                <LoadingSpinner />
            </div>
            <HomepageWidgetsScenesEmpty
                v-else-if="failed"
                icon="heroicons:exclamation-triangle"
                message="The feed could not be loaded."
            />
            <HomepageWidgetsScenesEmpty
                v-else-if="groups.length === 0"
                :icon="FEED_ICON"
                :message="
                    hasPeople
                        ? 'Nothing new from the people you follow.'
                        : 'Follow people to see what they like, rate and share here.'
                "
            />
            <div v-else class="grid gap-3 md:grid-cols-2">
                <FeedEntry v-for="g in groups" :key="g.id" :group="g" compact />
            </div>
        </template>
    </div>
</template>
