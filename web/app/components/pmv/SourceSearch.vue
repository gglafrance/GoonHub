<script setup lang="ts">
import type { PmvSource } from '~/types/pmv';

// Searches a playlist, an actor or a tag to use as a source.
const props = defineProps<{ kind: PmvSource['kind'] }>();
const emit = defineEmits<{ add: [source: PmvSource] }>();

const { fetchPlaylists } = useApiPlaylists();
const { fetchActors } = useApiActors();
const { fetchTags } = useApiTags();

interface Found {
    key: string;
    name: string;
    detail: string;
    source: PmvSource;
}

const query = ref('');
const found = ref<Found[]>([]);
const loading = ref(false);
const error = ref('');
const LIMIT = 30;
const count = (n: number, what: string) => `${n} ${what}${n === 1 ? '' : 's'}`;

const readers: Record<string, (q: string) => Promise<Found[]>> = {
    playlist: async (q) => {
        const res = await fetchPlaylists({ search: q, limit: LIMIT });
        return res.data.map((p) => ({
            key: p.uuid,
            name: p.name,
            detail:
                p.kind === 'markers'
                    ? count(p.marker_count, 'marker')
                    : count(p.scene_count, 'scene'),
            source: { kind: 'playlist', playlist_uuid: p.uuid, name: p.name },
        }));
    },
    actor: async (q) => {
        const res: { data: { id: number; name: string; scene_count: number }[] } =
            await fetchActors(1, LIMIT, q, q ? undefined : 'scene_count_desc');
        return res.data.map((a) => ({
            key: String(a.id),
            name: a.name,
            detail: count(a.scene_count, 'scene'),
            source: { kind: 'actor', actor_id: a.id, name: a.name },
        }));
    },
    tag: async (q) => {
        const res: { data: { id: number; name: string; scene_count?: number }[] } =
            await fetchTags();
        return res.data
            .filter((t) => t.name.toLowerCase().includes(q.toLowerCase()))
            .slice(0, LIMIT)
            .map((t) => ({
                key: String(t.id),
                name: t.name,
                detail: t.scene_count === undefined ? '' : count(t.scene_count, 'scene'),
                source: { kind: 'tag', tag_id: t.id, name: t.name },
            }));
    },
};

let asked = 0;
const search = async () => {
    const mine = ++asked;
    loading.value = true;
    error.value = '';
    try {
        const list = (await readers[props.kind]?.(query.value.trim())) ?? [];
        if (mine === asked) found.value = list;
    } catch (e) {
        if (mine === asked) error.value = (e as Error).message;
    } finally {
        if (mine === asked) loading.value = false;
    }
};
let timer: ReturnType<typeof setTimeout> | null = null;
watch(query, () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(search, 250);
});
onMounted(search);
onBeforeUnmount(() => timer && clearTimeout(timer));
</script>

<template>
    <div class="border-border bg-panel/60 space-y-2 rounded-lg border p-3">
        <input
            v-model="query"
            type="text"
            :placeholder="`Search a ${kind}...`"
            class="border-border bg-surface w-full rounded-md border px-2.5 py-1.5 text-xs
                text-white placeholder-white/30 focus:border-white/20 focus:outline-none"
        />
        <UiErrorAlert v-if="error" :message="error" />
        <LoadingSpinner v-else-if="loading && !found.length" size="sm" />
        <p v-else-if="!found.length" class="text-dim text-xs">Nothing found.</p>
        <ul v-else class="max-h-56 overflow-y-auto">
            <li v-for="f in found" :key="f.key">
                <button
                    type="button"
                    class="text-dim flex w-full items-center gap-2 rounded px-2 py-1.5 text-left
                        text-xs hover:bg-white/5 hover:text-white"
                    @click="emit('add', f.source)"
                >
                    <span class="min-w-0 flex-1 truncate">{{ f.name }}</span>
                    <span class="font-mono text-[10px] opacity-60">{{ f.detail }}</span>
                </button>
            </li>
        </ul>
    </div>
</template>
