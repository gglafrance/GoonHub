<script setup lang="ts">
import type { FeedGroup } from '~/types/feed';
import type { SocialUser } from '~/types/social';

// Friends activity feed (docs/ACTIVITY_FEED.md): what the people I follow and my friends did,
// grouped, newest first, infinite scroll. Filters in the URL (?kinds=likes,ratings&user=<id>),
// "include my own activity" remembered on this device. New activities announced live show a
// pill that loads them.
definePageMeta({ middleware: ['auth'] });
useHead({ title: 'Feed' });

const route = useRoute();
const router = useRouter();
const api = useApiFeed();
const feedStore = useFeedStore();
const perms = useMyPermissions();

const canView = computed(() => perms.has('feed:view'));

const groups = ref<FeedGroup[]>([]);
const cursor = ref<string | null>(null);
const hasPeople = ref(true);
const loading = ref(false);
const loaded = ref(false);
const error = ref('');
const people = ref<SocialUser[]>([]);

const filterIds = computed<string[]>({
    get: () => {
        const raw = typeof route.query.kinds === 'string' ? route.query.kinds : '';
        const known = new Set(FEED_FILTERS.map((f) => f.id));
        return raw.split(',').filter((k) => known.has(k));
    },
    set: (ids) => {
        router.replace({
            query: { ...route.query, kinds: ids.length ? ids.join(',') : undefined },
        });
    },
});
const person = computed<number>({
    get: () => {
        const n = Number(route.query.user);
        return Number.isInteger(n) && n > 0 ? n : 0;
    },
    set: (id) => {
        router.replace({ query: { ...route.query, user: id ? String(id) : undefined } });
    },
});
const includeOwn = ref(false);
onMounted(() => {
    includeOwn.value = localStorage.getItem(FEED_INCLUDE_OWN_STORAGE_KEY) === '1';
});
watch(includeOwn, (v) => localStorage.setItem(FEED_INCLUDE_OWN_STORAGE_KEY, v ? '1' : '0'));

const filtered = computed(() => filterIds.value.length > 0 || person.value > 0);

let seq = 0;
async function load(reset: boolean) {
    if (!canView.value) return;
    if (!reset && (loading.value || !cursor.value)) return;
    const mine = ++seq;
    loading.value = true;
    error.value = '';
    try {
        const page = await api.fetchFeed({
            kinds: feedKindsOf(filterIds.value),
            userId: person.value || null,
            includeOwn: includeOwn.value,
            cursor: reset ? null : cursor.value,
            limit: FEED_PAGE_SIZE,
        });
        if (mine !== seq) return;
        groups.value = reset ? page.items : [...groups.value, ...page.items];
        cursor.value = page.next_cursor;
        hasPeople.value = page.has_people;
        loaded.value = true;
        if (reset) {
            feedStore.resetFresh();
            feedStore.markSeen();
        }
    } catch (e) {
        if (mine !== seq) return;
        error.value = e instanceof Error ? e.message : 'Failed to load the feed';
    } finally {
        if (mine === seq) loading.value = false;
    }
}

function showNew() {
    window.scrollTo({ top: 0, behavior: 'smooth' });
    load(true);
}

watch([filterIds, person, includeOwn], () => load(true));

onMounted(async () => {
    load(true);
    if (!canView.value) return;
    try {
        people.value = (await api.fetchFeedPeople()).users;
    } catch {
        // the person filter only offers Everyone
    }
});
</script>

<template>
    <div class="mx-auto max-w-3xl px-4 py-6 sm:px-5">
        <div class="mb-4 flex items-center justify-between gap-3">
            <h1 class="flex items-center gap-2 text-lg font-semibold text-white">
                <Icon :name="FEED_ICON" size="18" class="text-lava" />
                Feed
            </h1>
            <NuxtLink
                to="/settings?tab=privacy"
                class="text-dim hover:text-lava text-[11px] transition-colors"
            >
                Who sees my activity
            </NuxtLink>
        </div>

        <div
            v-if="!canView"
            class="border-border bg-panel/40 text-dim rounded-xl border px-6 py-12 text-center
                text-sm"
        >
            The activity feed is not available for your account.
        </div>
        <template v-else>
            <FeedFilters
                v-model:filters="filterIds"
                v-model:person="person"
                v-model:include-own="includeOwn"
                :people="people"
                class="mb-4"
            />

            <!-- New activities announced live -->
            <div
                v-if="feedStore.fresh > 0 && loaded"
                class="pointer-events-none sticky top-[calc(var(--app-header-h)+0.5rem)] z-20 mb-3
                    flex justify-center"
            >
                <button
                    type="button"
                    class="bg-lava pointer-events-auto flex items-center gap-1.5 rounded-full px-4
                        py-1.5 text-xs font-semibold text-white shadow-lg backdrop-blur
                        transition-transform hover:scale-105"
                    @click="showNew"
                >
                    <Icon name="heroicons:arrow-up" size="12" />
                    {{ feedStore.fresh }} new activit{{ feedStore.fresh === 1 ? 'y' : 'ies' }}
                </button>
            </div>

            <ErrorAlert v-if="error" :message="error" class="mb-4" />

            <div v-if="!loaded && loading" class="flex justify-center py-12">
                <LoadingSpinner label="Loading the feed..." />
            </div>
            <FeedEmpty
                v-else-if="loaded && groups.length === 0 && !cursor"
                :has-people="hasPeople"
                :filtered="filtered"
            />
            <div v-else class="space-y-3">
                <FeedEntry v-for="g in groups" :key="g.id" :group="g" />
                <SceneListInfiniteLoader
                    :has-more="!!cursor"
                    :loading="loading"
                    :total="groups.length"
                    noun="item"
                    @load-more="load(false)"
                />
            </div>
        </template>
    </div>
</template>
