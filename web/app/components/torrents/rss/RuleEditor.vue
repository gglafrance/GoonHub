<script setup lang="ts">
// Editor of an auto-download rule (modal) with a live preview of the matching articles
// (GoonHub's evaluation of qBittorrent's syntax, without the episode filter).
import type {
    TorrentRssOverview,
    TorrentRssPreview,
    TorrentRssRule,
    TorrentRssRuleInput,
} from '~/types/torrentRss';

const props = defineProps<{ rule: TorrentRssRule | null; overview: TorrentRssOverview }>();
const emit = defineEmits<{ close: []; saved: [] }>();

const api = useApiTorrentRss();
const opts = computed(() => props.overview.options);
const form = ref<TorrentRssRuleInput>(
    props.rule
        ? {
              name: props.rule.name,
              enabled: props.rule.enabled,
              must_contain: props.rule.must_contain,
              must_not_contain: props.rule.must_not_contain,
              use_regex: props.rule.use_regex,
              episode_filter: props.rule.episode_filter,
              smart_filter: props.rule.smart_filter,
              feeds: [...props.rule.feeds],
              ignore_days: props.rule.ignore_days,
              category: props.rule.category,
              storage_path_id: props.rule.storage_path_id ?? opts.value.default_storage_path_id,
              add_stopped: props.rule.add_stopped ?? false,
          }
        : {
              name: '',
              enabled: true,
              must_contain: '',
              must_not_contain: '',
              use_regex: false,
              episode_filter: '',
              smart_filter: false,
              feeds: props.overview.feeds.map((f) => f.url),
              ignore_days: 0,
              category: opts.value.default_category,
              storage_path_id: opts.value.default_storage_path_id,
              add_stopped: true,
          },
);
const writablePaths = computed(() => opts.value.storage_paths.filter((p) => !p.read_only));
const preview = ref<TorrentRssPreview | null>(null);
const saving = ref(false);
const error = ref('');

let timer: ReturnType<typeof setTimeout> | null = null;
watch(
    () => [
        form.value.must_contain,
        form.value.must_not_contain,
        form.value.use_regex,
        form.value.feeds,
    ],
    () => {
        if (timer) clearTimeout(timer);
        timer = setTimeout(async () => {
            try {
                preview.value = await api.previewRule(form.value);
            } catch {
                preview.value = null;
            }
        }, 400);
    },
    { immediate: true, deep: true },
);
onBeforeUnmount(() => timer && clearTimeout(timer));

function toggleFeed(url: string) {
    const f = form.value.feeds;
    form.value.feeds = f.includes(url) ? f.filter((x) => x !== url) : [...f, url];
}

async function save() {
    saving.value = true;
    error.value = '';
    try {
        if (props.rule && props.rule.name !== form.value.name.trim()) {
            await api.setRule(form.value);
            await api.removeRule(props.rule.name);
        } else {
            await api.setRule(form.value);
        }
        emit('saved');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the rule';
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
            <div class="glass-panel border-border w-full max-w-3xl space-y-4 border p-5">
                <div class="flex items-center justify-between">
                    <h3 class="text-sm font-semibold text-white">
                        {{ rule ? 'Edit rule' : 'New rule' }}
                    </h3>
                    <button type="button" class="text-dim hover:text-white" @click="emit('close')">
                        <Icon name="heroicons:x-mark" size="18" />
                    </button>
                </div>
                <div class="grid gap-3 sm:grid-cols-2">
                    <label class="text-dim text-[11px]">
                        Name
                        <input
                            v-model="form.name"
                            :disabled="!!rule?.follow_actor_id"
                            :title="
                                rule?.follow_actor_id
                                    ? 'The rule of a followed performer keeps its name'
                                    : ''
                            "
                            :class="input"
                        />
                    </label>
                    <div class="flex items-end justify-between gap-3">
                        <span class="text-dim text-[11px]">Enabled</span>
                        <UiToggle v-model="form.enabled" />
                    </div>
                    <label class="text-dim text-[11px] sm:col-span-2">
                        Must contain
                        <input v-model="form.must_contain" :class="[input, 'font-mono']" />
                        <span class="text-dim text-[10px]">
                            <template v-if="form.use_regex"
                                >One regular expression (case-insensitive).</template
                            >
                            <template v-else>
                                Words separated by spaces must all appear; | separates alternatives;
                                * and ? are wildcards.
                            </template>
                        </span>
                    </label>
                    <label class="text-dim text-[11px] sm:col-span-2">
                        Must not contain
                        <input v-model="form.must_not_contain" :class="[input, 'font-mono']" />
                    </label>
                    <label class="text-dim flex items-center gap-2 text-[11px]">
                        <input v-model="form.use_regex" type="checkbox" class="accent-lava" />
                        Regular expressions
                    </label>
                    <label class="text-dim flex items-center gap-2 text-[11px]">
                        <input v-model="form.smart_filter" type="checkbox" class="accent-lava" />
                        Smart episode filter
                    </label>
                    <label class="text-dim text-[11px]">
                        Episode filter
                        <input
                            v-model="form.episode_filter"
                            placeholder="e.g. 1x2-;"
                            :class="input"
                        />
                    </label>
                    <label class="text-dim text-[11px]">
                        Ignore later matches for (days, 0: never)
                        <input
                            v-model.number="form.ignore_days"
                            type="number"
                            min="0"
                            :class="input"
                        />
                    </label>
                    <label class="text-dim text-[11px]">
                        Save to
                        <select v-model="form.storage_path_id" :class="input">
                            <option v-for="p in writablePaths" :key="p.id" :value="p.id">
                                {{ p.name }}
                            </option>
                        </select>
                    </label>
                    <label class="text-dim text-[11px]">
                        Category
                        <select v-model="form.category" :class="input">
                            <option value="">None</option>
                            <option v-for="c in opts.categories" :key="c.name" :value="c.name">
                                {{ c.name }}
                            </option>
                        </select>
                    </label>
                    <label class="text-dim flex items-center gap-2 text-[11px] sm:col-span-2">
                        <input v-model="form.add_stopped" type="checkbox" class="accent-lava" />
                        Add the torrents stopped (pick the files, then start them)
                    </label>
                </div>
                <div>
                    <p class="text-dim mb-1 text-[11px]">Feeds</p>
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
                <div class="border-border rounded-lg border p-3">
                    <p class="text-dim mb-1 text-[11px]">
                        Matching articles
                        <template v-if="preview && !preview.error">
                            : {{ preview.total }} of {{ preview.scanned }}
                        </template>
                    </p>
                    <p v-if="preview?.error" class="text-[11px] text-amber-400">
                        {{ preview.error }}
                    </p>
                    <ul
                        v-else-if="preview"
                        class="max-h-48 space-y-0.5 overflow-y-auto text-[11px]"
                    >
                        <li
                            v-for="m in preview.matches"
                            :key="m.feed + m.article_id"
                            class="truncate text-white"
                        >
                            {{ m.title }}
                        </li>
                    </ul>
                </div>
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
                        :disabled="saving || !form.name.trim()"
                        @click="save"
                    >
                        {{ saving ? 'Saving...' : 'Save' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
