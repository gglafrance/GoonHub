<script setup lang="ts">
import type { RankedType } from '~/types/duels';
import type { PoolArg } from '~/utils/rankedItems';

// Chooses what a pool is about: a playlist, a saved search, an actor, a studio, a tag, a marker
// label or a tier list. Actors, studios, playlists are searched on the server, the short lists
// are filtered here.
export interface PoolEntity {
    id?: number;
    uuid?: string;
    name: string;
    info?: string;
}
const props = defineProps<{ kind: PoolArg; type: RankedType; modelValue: string }>();
const emit = defineEmits<{ 'update:modelValue': [key: string]; picked: [entity: PoolEntity] }>();

const LIMIT = 60;
const { fetchPlaylists } = useApiPlaylists();
const { fetchActors } = useApiActors();
const { fetchStudios } = useApiStudios();
const { fetchTags } = useApiTags();
const { fetchSavedSearches } = useApiSavedSearches();
const { fetchLabelSuggestions } = useApiMarkers();
const { fetchTierLists } = useApiTierLists();
const duels = useDuelsStore();

const query = ref('');
const options = ref<PoolEntity[]>([]);
const loading = ref(false);
const error = ref('');

const scenesCount = (n: number) => `${n} video${n === 1 ? '' : 's'}`;

const LOADERS: Record<PoolArg, (q: string) => Promise<PoolEntity[]>> = {
    playlist: async (search) => {
        const kind = props.type === 'marker' ? 'markers' : props.type === 'actor' ? 'scenes' : '';
        const res = await fetchPlaylists({
            owner: 'all',
            limit: LIMIT,
            sort: 'updated_at_desc',
            search,
            kind,
        });
        return res.data
            .filter((p) => props.type !== 'scene' || p.kind !== 'markers')
            .map((p) => ({ uuid: p.uuid, name: p.name, info: p.owner.username }));
    },
    saved_search: async () =>
        ((await fetchSavedSearches()).data ?? []).map((s) => ({ uuid: s.uuid, name: s.name })),
    actor: async (q) => {
        const res = await fetchActors(1, LIMIT, q, 'scene_count_desc');
        return (res.data ?? []).map((a: { id: number; name: string; scene_count: number }) => ({
            id: a.id,
            name: a.name,
            info: scenesCount(a.scene_count),
        }));
    },
    studio: async (q) => {
        const res = await fetchStudios(1, LIMIT, q, 'scene_count_desc');
        return (res.data ?? []).map((s: { id: number; name: string; scene_count: number }) => ({
            id: s.id,
            name: s.name,
            info: scenesCount(s.scene_count),
        }));
    },
    tag: async () =>
        ((await fetchTags()).data ?? []).map(
            (t: { id: number; name: string; scene_count: number }) => ({
                id: t.id,
                name: t.name,
                info: scenesCount(t.scene_count),
            }),
        ),
    label: async () =>
        (await fetchLabelSuggestions()).labels
            .filter((l) => !!l.id)
            .map((l) => ({ id: l.id, name: l.label, info: String(l.count) })),
    list: async () => {
        if (!duels.canViewTierLists) return [];
        const [mine, others] = await Promise.all([
            fetchTierLists({ scope: 'mine', type: props.type, limit: LIMIT }),
            fetchTierLists({ scope: 'others', type: props.type, limit: LIMIT }),
        ]);
        return [...mine.lists, ...others.lists].map((l) => ({
            uuid: l.uuid,
            name: l.name,
            info: l.mine ? rankedCount(l.item_count, l.item_type) : l.owner.username,
        }));
    },
};
const searched = computed(() => ['playlist', 'actor', 'studio'].includes(props.kind));

let seq = 0;
async function load() {
    const mine = ++seq;
    loading.value = true;
    error.value = '';
    try {
        const found = await LOADERS[props.kind](searched.value ? query.value.trim() : '');
        if (mine === seq) options.value = found;
    } catch (e) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load';
    } finally {
        if (mine === seq) loading.value = false;
    }
}
let timer: ReturnType<typeof setTimeout> | null = null;
watch(query, () => {
    if (!searched.value) return;
    if (timer) clearTimeout(timer);
    timer = setTimeout(load, 250);
});
watch(
    () => [props.kind, props.type],
    () => {
        query.value = '';
        options.value = [];
        void load();
    },
    { immediate: true },
);
onBeforeUnmount(() => timer && clearTimeout(timer));

const shown = computed(() => {
    const q = query.value.trim().toLowerCase();
    const list = searched.value
        ? options.value
        : options.value.filter((o) => o.name.toLowerCase().includes(q));
    return list.slice(0, 200);
});
const keyOf = (o: PoolEntity) => o.uuid ?? String(o.id);

function pick(o: PoolEntity) {
    emit('update:modelValue', keyOf(o));
    emit('picked', o);
}
</script>

<template>
    <div class="border-border bg-void/60 overflow-hidden rounded-lg border">
        <input
            v-model="query"
            type="search"
            placeholder="Search"
            aria-label="Search"
            class="border-border w-full border-b bg-transparent px-3 py-2 text-xs text-white
                outline-none placeholder:text-white/30"
        />
        <div class="max-h-48 overflow-y-auto p-1">
            <p v-if="error" class="text-lava px-2 py-3 text-center text-xs">{{ error }}</p>
            <p v-else-if="loading && !shown.length" class="text-dim px-2 py-3 text-center text-xs">
                Loading...
            </p>
            <p v-else-if="!shown.length" class="text-dim px-2 py-3 text-center text-xs">
                Nothing found
            </p>
            <button
                v-for="o in shown"
                :key="keyOf(o)"
                type="button"
                class="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs
                    transition-colors"
                :class="
                    keyOf(o) === modelValue
                        ? 'bg-lava/15 text-lava'
                        : 'text-white/80 hover:bg-white/5'
                "
                :aria-pressed="keyOf(o) === modelValue"
                @click="pick(o)"
            >
                <span class="min-w-0 flex-1 truncate">{{ o.name }}</span>
                <span v-if="o.info" class="text-dim shrink-0 text-[10px]">{{ o.info }}</span>
            </button>
        </div>
    </div>
</template>
