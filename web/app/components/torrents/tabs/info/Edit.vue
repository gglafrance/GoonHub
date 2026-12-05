<script setup lang="ts">
// Category, tags and share limits of one torrent (torrents:manage).
import type { TorrentCategory, TorrentDetail } from '~/types/torrents';

const props = defineProps<{ torrent: TorrentDetail }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrents();
const categories = ref<TorrentCategory[]>([]);
const category = ref(props.torrent.category);
const newTag = ref('');
const ratio = ref(props.torrent.ratio_limit);
const seeding = ref(props.torrent.seeding_time_limit);
const inactive = ref(props.torrent.inactive_seeding_time_limit);
const busy = ref(false);
const message = ref('');
const error = ref('');

onMounted(async () => {
    try {
        categories.value = (await api.listCategories()).categories;
    } catch {
        // the select keeps the current category
    }
});

async function run(fn: () => Promise<unknown>, done: string) {
    busy.value = true;
    message.value = '';
    error.value = '';
    try {
        await fn();
        message.value = done;
        setTimeout(() => emit('changed'), 800);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed';
    } finally {
        busy.value = false;
    }
}

const ids = computed(() => [props.torrent.id]);
const input =
    'border-border bg-surface w-full rounded-md border px-2 py-1 text-xs text-white outline-none';
const btn =
    'border-border text-muted hover:border-lava/30 rounded-md border px-2 py-1 text-[11px] hover:text-white disabled:opacity-40';
</script>

<template>
    <div class="glass-panel space-y-4 p-4 text-xs">
        <div>
            <h3 class="mb-1.5 font-semibold text-white">Category</h3>
            <div class="flex gap-1.5">
                <select v-model="category" :class="input" aria-label="Category">
                    <option value="">No category</option>
                    <option v-for="c in categories" :key="c.name" :value="c.name">
                        {{ c.name }}
                    </option>
                </select>
                <button
                    type="button"
                    :class="btn"
                    :disabled="busy || category === torrent.category"
                    @click="run(() => api.setCategory(ids, category), 'Category set')"
                >
                    Set
                </button>
            </div>
        </div>
        <div>
            <h3 class="mb-1.5 font-semibold text-white">Tags</h3>
            <div class="mb-1.5 flex flex-wrap gap-1">
                <span
                    v-for="tag in torrent.tags"
                    :key="tag"
                    class="border-border flex items-center gap-1 rounded-full border px-2 py-0.5"
                >
                    {{ tag }}
                    <button
                        type="button"
                        class="text-dim hover:text-lava"
                        :aria-label="`Remove ${tag}`"
                        :disabled="busy"
                        @click="run(() => api.changeTags(ids, [], [tag]), 'Tag removed')"
                    >
                        <Icon name="heroicons:x-mark" size="10" />
                    </button>
                </span>
                <span v-if="torrent.tags.length === 0" class="text-dim">No tags</span>
            </div>
            <div class="flex gap-1.5">
                <input v-model="newTag" placeholder="New tag" :class="input" />
                <button
                    type="button"
                    :class="btn"
                    :disabled="busy || !newTag.trim()"
                    @click="
                        run(() => api.changeTags(ids, [newTag], []), 'Tag added');
                        newTag = '';
                    "
                >
                    Add
                </button>
            </div>
        </div>
        <div>
            <h3 class="mb-1 font-semibold text-white">Share limits</h3>
            <p class="text-dim mb-1.5 text-[11px]">-2 uses the global limit, -1 means unlimited.</p>
            <div class="grid grid-cols-3 gap-1.5">
                <label class="text-dim">
                    Ratio
                    <input
                        v-model.number="ratio"
                        type="number"
                        step="0.1"
                        min="-2"
                        :class="input"
                    />
                </label>
                <label class="text-dim">
                    Seeding (min)
                    <input v-model.number="seeding" type="number" min="-2" :class="input" />
                </label>
                <label class="text-dim">
                    Inactive (min)
                    <input v-model.number="inactive" type="number" min="-2" :class="input" />
                </label>
            </div>
            <button
                type="button"
                :class="[btn, 'mt-1.5']"
                :disabled="busy"
                @click="
                    run(
                        () =>
                            api.setShareLimits(ids, {
                                ratio_limit: ratio,
                                seeding_time_limit: seeding,
                                inactive_seeding_time_limit: inactive,
                            }),
                        'Share limits set',
                    )
                "
            >
                Apply limits
            </button>
        </div>
        <p v-if="message" class="text-emerald">{{ message }}</p>
        <p v-if="error" class="text-lava">{{ error }}</p>
    </div>
</template>
