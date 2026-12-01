<script setup lang="ts">
// RSS of qBittorrent (docs/TORRENTS.md, "Seeding policies, trackers and RSS"): feeds and
// their articles, auto-download rules, performer follows. torrents:rss (feed URLs carry
// passkeys).
import type { TorrentRssOverview } from '~/types/torrentRss';

definePageMeta({
    middleware: 'auth',
    permissions: ['torrents:rss'],
});
useHead({ title: 'RSS' });

const route = useRoute();
const router = useRouter();
const api = useApiTorrentRss();
const overview = ref<TorrentRssOverview | null>(null);
const loading = ref(true);
const error = ref('');

const VIEWS = [
    { id: 'feeds', label: 'Feeds', icon: 'heroicons:rss' },
    { id: 'rules', label: 'Rules', icon: 'heroicons:funnel' },
    { id: 'follows', label: 'Followed performers', icon: 'heroicons:user-plus' },
] as const;
type ViewId = (typeof VIEWS)[number]['id'];
const view = computed<ViewId>(() => {
    const q = route.query.view;
    return VIEWS.some((v) => v.id === q) ? (q as ViewId) : 'feeds';
});

async function load() {
    try {
        overview.value = await api.overview();
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the RSS feeds';
    } finally {
        loading.value = false;
    }
}

onMounted(load);
</script>

<template>
    <div class="mx-auto max-w-415 px-4 py-6 sm:px-5">
        <div class="mb-4">
            <h1 class="text-lg font-bold text-white">RSS</h1>
            <p class="text-dim mt-1 text-xs">
                Feeds and automatic downloads of qBittorrent. New torrents always get an explicit
                save path from a storage path, never the automatic management.
            </p>
        </div>
        <TorrentsPageNav />

        <div class="mb-4 flex gap-1">
            <button
                v-for="v in VIEWS"
                :key="v.id"
                type="button"
                class="flex items-center gap-1.5 rounded-md px-3 py-1 text-xs"
                :class="view === v.id ? 'bg-lava/10 text-lava' : 'text-dim hover:text-white'"
                @click="router.replace({ query: { ...route.query, view: v.id } })"
            >
                <Icon :name="v.icon" size="13" />
                {{ v.label }}
            </button>
        </div>

        <div v-if="loading" class="text-dim py-10 text-center text-xs">Loading...</div>
        <div
            v-else-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <template v-else-if="overview">
            <TorrentsRssFeeds v-if="view === 'feeds'" :overview="overview" @changed="load" />
            <TorrentsRssRules v-else-if="view === 'rules'" :overview="overview" @changed="load" />
            <TorrentsRssFollows v-else :overview="overview" @changed="load" />
        </template>
    </div>
</template>
