<script setup lang="ts">
// Auto-download rules: list, editor (with a matching preview), removal, and the articles
// qBittorrent itself matches for a saved rule.
import type { TorrentRssOverview, TorrentRssRule } from '~/types/torrentRss';

const props = defineProps<{ overview: TorrentRssOverview }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrentRss();
const editing = ref<TorrentRssRule | null>(null);
const creating = ref(false);
const removing = ref<TorrentRssRule | null>(null);
const matches = ref<{ name: string; byFeed: Record<string, string[]> } | null>(null);
const error = ref('');

const storageName = (id: number | null) =>
    id == null
        ? 'qBittorrent default'
        : (props.overview.options.storage_paths.find((p) => p.id === id)?.name ?? `#${id}`);
const feedName = (url: string) =>
    props.overview.feeds.find((f) => f.url === url)?.path ?? 'unknown feed';
const followName = (actorId?: number) =>
    actorId ? props.overview.follows.find((f) => f.actor_id === actorId)?.actor_name : undefined;

async function showMatches(r: TorrentRssRule) {
    error.value = '';
    try {
        matches.value = { name: r.name, byFeed: (await api.matching(r.name)).matches };
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to read the matches';
    }
}

async function confirmRemove() {
    const r = removing.value;
    removing.value = null;
    if (!r) return;
    try {
        await api.removeRule(r.name);
        emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to remove the rule';
    }
}

function closeEditor(saved: boolean) {
    editing.value = null;
    creating.value = false;
    if (saved) emit('changed');
}
</script>

<template>
    <div class="space-y-3">
        <div class="flex items-center justify-between">
            <p class="text-dim text-xs">{{ overview.rules.length }} rules</p>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-md px-3 py-1 text-xs font-semibold
                    text-white"
                @click="creating = true"
            >
                New rule
            </button>
        </div>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
        <p v-if="overview.rules.length === 0" class="glass-panel text-dim p-6 text-center text-xs">
            No rule yet.
        </p>
        <ul class="space-y-2">
            <li v-for="r in overview.rules" :key="r.name" class="glass-panel p-3">
                <div class="flex flex-wrap items-start gap-2">
                    <div class="min-w-0 flex-1">
                        <p class="text-xs font-medium text-white">
                            {{ r.name }}
                            <span v-if="!r.enabled" class="text-dim font-normal">(off)</span>
                            <span
                                v-if="r.follow_actor_id"
                                class="bg-lava/10 text-lava ml-1 rounded px-1.5 py-0.5 text-[10px]
                                    font-normal"
                            >
                                follows {{ followName(r.follow_actor_id) ?? 'a performer' }}
                            </span>
                        </p>
                        <p
                            class="text-dim mt-0.5 truncate font-mono text-[10px]"
                            :title="r.must_contain"
                        >
                            {{ r.use_regex ? 'regex' : 'contains' }}:
                            {{ r.must_contain || '(anything)' }}
                            <template v-if="r.must_not_contain">
                                . not: {{ r.must_not_contain }}</template
                            >
                        </p>
                        <p class="text-dim text-[10px]">
                            {{ r.feeds.length ? r.feeds.map(feedName).join(', ') : 'no feed' }} .
                            {{ storageName(r.storage_path_id) }}
                            <template v-if="r.category"> . {{ r.category }}</template>
                            <template v-if="r.add_stopped"> . added stopped</template>
                            <template v-if="r.last_match">
                                . last match {{ r.last_match }}</template
                            >
                        </p>
                    </div>
                    <div class="flex gap-2 text-[11px]">
                        <button
                            type="button"
                            class="text-dim hover:text-white"
                            @click="showMatches(r)"
                        >
                            Matches
                        </button>
                        <button
                            type="button"
                            class="text-dim hover:text-white"
                            @click="editing = r"
                        >
                            Edit
                        </button>
                        <button
                            type="button"
                            class="text-dim hover:text-lava"
                            @click="removing = r"
                        >
                            Remove
                        </button>
                    </div>
                </div>
                <div
                    v-if="matches?.name === r.name"
                    class="border-border mt-2 border-t pt-2 text-[11px]"
                >
                    <p v-if="Object.keys(matches.byFeed).length === 0" class="text-dim">
                        qBittorrent matches no article of its feeds.
                    </p>
                    <div v-for="(titles, feed) in matches.byFeed" :key="feed">
                        <p class="text-muted">{{ feed }} ({{ titles.length }})</p>
                        <ul class="text-dim ml-3 list-disc">
                            <li v-for="t in titles.slice(0, 50)" :key="t">{{ t }}</li>
                        </ul>
                    </div>
                </div>
            </li>
        </ul>
        <TorrentsRssRuleEditor
            v-if="editing || creating"
            :rule="editing"
            :overview="overview"
            @close="closeEditor(false)"
            @saved="closeEditor(true)"
        />
        <UiConfirmModal
            :visible="removing !== null"
            title="Remove this rule?"
            confirm-label="Remove"
            @close="removing = null"
            @confirm="confirmRemove"
        >
            <p>
                {{ removing?.name }} stops downloading new articles. Torrents already added stay.
                <template v-if="removing?.follow_actor_id">The performer is unfollowed.</template>
            </p>
        </UiConfirmModal>
    </div>
</template>
