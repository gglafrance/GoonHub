<script setup lang="ts">
// Feeds: list (refresh, remove), add form (name + URL), and the articles of the selected one.
import type { TorrentRssFeed, TorrentRssOverview } from '~/types/torrentRss';

const props = defineProps<{ overview: TorrentRssOverview }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrentRss();
const selected = ref<string>(props.overview.feeds[0]?.path ?? '');
const newName = ref('');
const newUrl = ref('');
const busy = ref(false);
const error = ref('');
const removing = ref<TorrentRssFeed | null>(null);

async function act(fn: () => Promise<unknown>, after = true) {
    busy.value = true;
    error.value = '';
    try {
        await fn();
        if (after) emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The request failed';
    } finally {
        busy.value = false;
    }
}

async function addFeed() {
    await act(() => api.addFeed(newUrl.value.trim(), newName.value.trim()));
    if (!error.value) {
        selected.value = newName.value.trim();
        newName.value = newUrl.value = '';
    }
}

async function confirmRemove() {
    const f = removing.value;
    removing.value = null;
    if (f) await act(() => api.removeFeed(f.path));
}

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <div class="grid gap-4 lg:grid-cols-[18rem_1fr]">
        <aside class="space-y-3">
            <div class="glass-panel p-3">
                <div class="mb-2 flex items-center justify-between">
                    <h2 class="text-xs font-semibold text-white">Feeds</h2>
                    <button
                        type="button"
                        class="text-dim text-[11px] hover:text-white disabled:opacity-40"
                        :disabled="busy"
                        title="Refresh every feed"
                        @click="act(() => api.refreshFeed(''), false)"
                    >
                        <Icon name="heroicons:arrow-path" size="12" />
                    </button>
                </div>
                <p v-if="overview.feeds.length === 0" class="text-dim text-[11px]">No feed yet.</p>
                <ul class="space-y-0.5">
                    <li v-for="f in overview.feeds" :key="f.path">
                        <button
                            type="button"
                            class="group flex w-full items-center gap-2 rounded-md px-2 py-1.5
                                text-left text-xs"
                            :class="
                                selected === f.path
                                    ? 'bg-lava/10 text-white'
                                    : 'text-muted hover:bg-white/5'
                            "
                            @click="selected = f.path"
                        >
                            <Icon
                                name="heroicons:rss"
                                size="12"
                                :class="
                                    f.has_error
                                        ? 'text-lava'
                                        : f.is_loading
                                          ? 'text-amber-400'
                                          : 'text-dim'
                                "
                            />
                            <span class="min-w-0 flex-1 truncate" :title="f.path">{{
                                f.path
                            }}</span>
                            <span v-if="f.unread_count" class="text-lava text-[10px] tabular-nums">
                                {{ f.unread_count }}
                            </span>
                            <span
                                class="text-dim hover:text-lava hidden group-hover:inline"
                                title="Remove the feed"
                                @click.stop="removing = f"
                            >
                                <Icon name="heroicons:trash" size="11" />
                            </span>
                        </button>
                    </li>
                </ul>
            </div>
            <div class="glass-panel space-y-2 p-3">
                <h2 class="text-xs font-semibold text-white">Add a feed</h2>
                <input v-model="newName" placeholder="Name" :class="input" />
                <input
                    v-model="newUrl"
                    placeholder="https://... (with your passkey)"
                    :class="input"
                />
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow w-full rounded-md px-3 py-1 text-xs
                        font-semibold text-white disabled:opacity-40"
                    :disabled="busy || !newName.trim() || !newUrl.trim()"
                    @click="addFeed"
                >
                    Add
                </button>
                <p class="text-dim text-[10px]">
                    The URL stays in qBittorrent and is only shown to RSS managers.
                </p>
            </div>
            <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
        </aside>
        <TorrentsRssArticles
            v-if="selected"
            :key="selected"
            :feed="overview.feeds.find((f) => f.path === selected) ?? null"
            :options="overview.options"
            @refresh="act(() => api.refreshFeed(selected), false)"
        />
        <UiConfirmModal
            :visible="removing !== null"
            title="Remove this feed?"
            confirm-label="Remove"
            @close="removing = null"
            @confirm="confirmRemove"
        >
            <p>
                {{ removing?.path }} is removed from qBittorrent with its articles. Torrents already
                added stay.
            </p>
        </UiConfirmModal>
    </div>
</template>
