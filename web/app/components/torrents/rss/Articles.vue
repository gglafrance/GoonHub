<script setup lang="ts">
// Articles of a feed. "Add" downloads the article's torrent server side (its URL never leaves
// the server) and opens the Add dialog with it; when GoonHub cannot download it, "Send to
// qBittorrent" lets qBittorrent fetch it (added stopped, files picked afterwards).
import type { TorrentRssArticle, TorrentRssFeed } from '~/types/torrentRss';
import type { TorrentAddOptions, TorrentInspectItem } from '~/types/torrents';

const props = defineProps<{ feed: TorrentRssFeed | null; options: TorrentAddOptions }>();
const emit = defineEmits<{ refresh: [] }>();

const api = useApiTorrentRss();
const perms = useMyPermissions();
const canAdd = computed(() => perms.has('torrents:add'));
const articles = ref<TorrentRssArticle[]>([]);
const loading = ref(true);
const error = ref('');
const filter = ref('');
const busyId = ref('');
const failed = ref<Record<string, string>>({});
const sent = ref<Record<string, boolean>>({});
const addItems = ref<TorrentInspectItem[]>([]);
const addOpen = ref(false);

async function load() {
    if (!props.feed) return;
    loading.value = true;
    try {
        const res = await api.articles(props.feed.path);
        articles.value = res.feeds[0]?.articles ?? [];
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the articles';
    } finally {
        loading.value = false;
    }
}
onMounted(load);

const shown = computed(() => {
    const q = filter.value.trim().toLowerCase();
    return q ? articles.value.filter((a) => a.title.toLowerCase().includes(q)) : articles.value;
});

function clearFailure(id: string) {
    failed.value = Object.fromEntries(Object.entries(failed.value).filter(([k]) => k !== id));
}

async function add(a: TorrentRssArticle) {
    if (!props.feed) return;
    busyId.value = a.id;
    try {
        const res = await api.inspectArticle(props.feed.path, a.id);
        addItems.value = res.items;
        addOpen.value = true;
        clearFailure(a.id);
    } catch (e) {
        failed.value = { ...failed.value, [a.id]: e instanceof Error ? e.message : 'Failed' };
    } finally {
        busyId.value = '';
    }
}

async function send(a: TorrentRssArticle) {
    if (!props.feed) return;
    busyId.value = a.id;
    try {
        await api.sendArticle(
            props.feed.path,
            a.id,
            props.options.default_storage_path_id,
            props.options.default_category,
        );
        sent.value = { ...sent.value, [a.id]: true };
        clearFailure(a.id);
    } catch (e) {
        failed.value = { ...failed.value, [a.id]: e instanceof Error ? e.message : 'Failed' };
    } finally {
        busyId.value = '';
    }
}
</script>

<template>
    <section class="glass-panel min-w-0 p-4">
        <p v-if="!feed" class="text-dim text-xs">This feed is gone.</p>
        <template v-else>
            <header class="mb-3 flex flex-wrap items-start justify-between gap-2">
                <div class="min-w-0">
                    <h2 class="truncate text-sm font-semibold text-white">
                        {{ feed.title || feed.name }}
                    </h2>
                    <p class="text-dim truncate font-mono text-[10px]" :title="feed.url">
                        {{ feed.url }}
                    </p>
                    <p v-if="feed.has_error" class="text-lava text-[11px]">
                        The last refresh failed.
                    </p>
                </div>
                <div class="flex gap-2">
                    <input
                        v-model="filter"
                        placeholder="Filter"
                        class="border-border bg-surface focus:border-lava/40 w-40 rounded-md border
                            px-2 py-1 text-xs text-white outline-none"
                    />
                    <button
                        type="button"
                        class="border-border text-muted rounded-md border px-2 py-1 text-xs
                            hover:text-white"
                        @click="
                            emit('refresh');
                            load();
                        "
                    >
                        Refresh
                    </button>
                </div>
            </header>
            <div v-if="loading" class="text-dim py-6 text-center text-xs">Loading...</div>
            <p v-else-if="error" class="text-lava text-xs">{{ error }}</p>
            <p v-else-if="shown.length === 0" class="text-dim py-6 text-center text-xs">
                No article.
            </p>
            <ul v-else class="divide-border/50 divide-y">
                <li v-for="a in shown" :key="a.id" class="py-2">
                    <div class="flex items-start gap-2">
                        <div class="min-w-0 flex-1">
                            <p
                                class="text-xs break-words"
                                :class="a.is_read ? 'text-muted' : 'text-white'"
                            >
                                {{ a.title }}
                            </p>
                            <p class="text-dim mt-0.5 flex flex-wrap gap-x-2 text-[10px]">
                                <span v-if="a.date">{{ a.date }}</span>
                                <a
                                    v-if="a.link"
                                    :href="a.link"
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    class="hover:text-white"
                                >
                                    Page
                                </a>
                                <span v-if="a.is_magnet">magnet</span>
                            </p>
                            <p v-if="failed[a.id]" class="text-lava mt-0.5 text-[10px]">
                                {{ failed[a.id] }}
                            </p>
                        </div>
                        <template v-if="canAdd && a.has_torrent">
                            <span v-if="sent[a.id]" class="text-emerald shrink-0 text-[11px]"
                                >Sent</span
                            >
                            <button
                                v-else-if="failed[a.id] && !a.is_magnet"
                                type="button"
                                class="border-border text-muted shrink-0 rounded-md border px-2
                                    py-0.5 text-[11px] hover:text-white disabled:opacity-40"
                                :disabled="busyId === a.id"
                                title="qBittorrent downloads the torrent itself and adds it stopped"
                                @click="send(a)"
                            >
                                Send to qBittorrent
                            </button>
                            <button
                                type="button"
                                class="border-lava/40 text-lava hover:bg-lava/10 shrink-0 rounded-md
                                    border px-2 py-0.5 text-[11px] disabled:opacity-40"
                                :disabled="busyId === a.id"
                                @click="add(a)"
                            >
                                {{ busyId === a.id ? '...' : 'Add' }}
                            </button>
                        </template>
                    </div>
                </li>
            </ul>
        </template>
        <TorrentsAddModal
            v-if="canAdd"
            :visible="addOpen"
            :initial-items="addItems"
            @close="addOpen = false"
        />
    </section>
</template>
