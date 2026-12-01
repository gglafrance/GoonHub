<script setup lang="ts">
// Follow a performer: an auto-download rule matching the actor's name and aliases as whole
// words (kept in sync when they change), on the chosen feeds, saved to a storage path.
// Loads the feeds and options itself (usable from the actor page).
import type {
    TorrentRssFollow,
    TorrentRssFollowInput,
    TorrentRssOverview,
} from '~/types/torrentRss';

const props = defineProps<{
    actorId: number;
    /** Shown in the title ('' when unknown) */
    actorName: string;
    /** The existing follow (edit), if any */
    follow?: TorrentRssFollow | null;
}>();
const emit = defineEmits<{ close: []; saved: [follow: TorrentRssFollow] }>();

const api = useApiTorrentRss();
const overview = ref<TorrentRssOverview | null>(null);
const form = ref<TorrentRssFollowInput>({
    actor_id: props.actorId,
    feeds: [],
    must_not_contain: '',
    category: null,
    storage_path_id: null,
    add_stopped: true,
    enabled: true,
});
const loading = ref(true);
const saving = ref(false);
const error = ref('');

onMounted(async () => {
    try {
        const ov = await api.overview();
        overview.value = ov;
        const rule = props.follow
            ? ov.rules.find((r) => r.name === props.follow!.rule_name)
            : undefined;
        form.value = {
            actor_id: props.actorId,
            feeds: rule ? [...rule.feeds] : ov.feeds.map((f) => f.url),
            must_not_contain: rule?.must_not_contain ?? '',
            category: rule ? rule.category : ov.options.default_category,
            storage_path_id: rule?.storage_path_id ?? ov.options.default_storage_path_id,
            add_stopped: rule?.add_stopped ?? true,
            enabled: rule?.enabled ?? true,
        };
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the feeds';
    } finally {
        loading.value = false;
    }
});

function toggleFeed(url: string) {
    const f = form.value.feeds;
    form.value.feeds = f.includes(url) ? f.filter((x) => x !== url) : [...f, url];
}

async function save() {
    saving.value = true;
    error.value = '';
    try {
        const res = await api.follow(form.value);
        emit('saved', res.follow);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to follow';
    } finally {
        saving.value = false;
    }
}

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <Teleport to="body">
        <div
            class="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/70
                p-2 backdrop-blur-sm sm:p-6"
            @click.self="emit('close')"
        >
            <div class="glass-panel border-border w-full max-w-lg space-y-4 border p-5">
                <div class="flex items-center justify-between">
                    <h3 class="text-sm font-semibold text-white">
                        Follow {{ actorName || 'this performer' }} on RSS
                    </h3>
                    <button type="button" class="text-dim hover:text-white" @click="emit('close')">
                        <Icon name="heroicons:x-mark" size="18" />
                    </button>
                </div>
                <p class="text-dim text-[11px]">
                    qBittorrent downloads the new articles whose title contains the performer's name
                    or one of the aliases (whole words, any separator: "Jane Doe", "Jane.Doe",
                    "JaneDoe"). The rule follows renames and alias changes.
                </p>
                <div v-if="loading" class="text-dim py-4 text-center text-xs">Loading...</div>
                <template v-else-if="overview">
                    <p v-if="follow?.current_names.length" class="text-[11px] text-white">
                        Names: {{ follow.current_names.join(', ') }}
                    </p>
                    <div>
                        <p class="text-dim mb-1 text-[11px]">Feeds</p>
                        <p v-if="overview.feeds.length === 0" class="text-[11px] text-amber-400">
                            Add a feed first (Torrents > RSS).
                        </p>
                        <div class="flex flex-wrap gap-1.5">
                            <button
                                v-for="f in overview.feeds"
                                :key="f.url"
                                type="button"
                                class="rounded-md border px-2 py-0.5 text-[11px]"
                                :class="
                                    form.feeds.includes(f.url)
                                        ? 'border-lava/40 bg-lava/10 text-white'
                                        : 'border-border text-dim hover:text-white'
                                "
                                @click="toggleFeed(f.url)"
                            >
                                {{ f.path }}
                            </button>
                        </div>
                    </div>
                    <div class="grid gap-3 sm:grid-cols-2">
                        <label class="text-dim text-[11px]">
                            Save to
                            <select v-model="form.storage_path_id" :class="input">
                                <option
                                    v-for="p in overview.options.storage_paths.filter(
                                        (s) => !s.read_only,
                                    )"
                                    :key="p.id"
                                    :value="p.id"
                                >
                                    {{ p.name }}
                                </option>
                            </select>
                        </label>
                        <label class="text-dim text-[11px]">
                            Category
                            <select v-model="form.category" :class="input">
                                <option value="">None</option>
                                <option
                                    v-for="c in overview.options.categories"
                                    :key="c.name"
                                    :value="c.name"
                                >
                                    {{ c.name }}
                                </option>
                            </select>
                        </label>
                        <label class="text-dim text-[11px] sm:col-span-2">
                            Must not contain (regular expression, e.g. 720p|480p)
                            <input v-model="form.must_not_contain" :class="[input, 'font-mono']" />
                        </label>
                        <label class="text-dim flex items-center gap-2 text-[11px]">
                            <input v-model="form.add_stopped" type="checkbox" class="accent-lava" />
                            Add stopped
                        </label>
                        <label class="text-dim flex items-center gap-2 text-[11px]">
                            <input v-model="form.enabled" type="checkbox" class="accent-lava" />
                            Rule enabled
                        </label>
                    </div>
                </template>
                <p v-if="error" class="text-lava text-xs">{{ error }}</p>
                <div class="flex justify-end gap-2">
                    <button
                        type="button"
                        class="border-border rounded-lg border px-3 py-1.5 text-xs text-white"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        type="button"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                            font-semibold text-white disabled:opacity-40"
                        :disabled="saving || loading || !overview"
                        @click="save"
                    >
                        {{ saving ? 'Saving...' : follow ? 'Update' : 'Follow' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
