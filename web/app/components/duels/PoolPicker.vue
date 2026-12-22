<script setup lang="ts">
import type { ItemPool, PoolOrder, PoolPreview, PoolSource, RankedType } from '~/types/duels';

// What the items are taken from (docs/DUELS.md, "Pools"): a source, for some an entity, and
// which items to keep when there are more than the limit. Shows how many items that gives.
// Used to start duels, and by the tier lists (creation, automatic filling, adding items).
const props = defineProps<{ type: RankedType; modelValue: ItemPool | null; max: number }>();
const emit = defineEmits<{
    'update:modelValue': [pool: ItemPool | null];
    preview: [preview: PoolPreview | null];
}>();

const api = useApiDuels();
const store = useDuelsStore();

const sources = computed(() => POOL_SOURCES[props.type]);
const source = computed(() => props.modelValue?.source ?? sources.value[0]!.value);
const info = computed(() => poolSourceInfo(props.type, source.value));
const entity = computed(() => props.modelValue?.uuid ?? String(props.modelValue?.id ?? ''));
const order = computed(() => props.modelValue?.order ?? 'recent');

const update = (fields: Partial<ItemPool>) =>
    emit('update:modelValue', { source: source.value, ...props.modelValue, ...fields });

function setSource(value: PoolSource) {
    emit('update:modelValue', {
        source: value,
        order: order.value,
        ...(props.modelValue?.limit ? { limit: props.modelValue.limit } : {}),
    });
}
const setOrder = (value: PoolOrder) => update({ order: value });
function setLimit(raw: string) {
    const n = Math.round(Number(raw));
    const next = { ...props.modelValue, source: source.value } as ItemPool;
    if (raw && n > 0) next.limit = Math.min(n, props.max);
    else delete next.limit;
    emit('update:modelValue', next);
}

// Another type has other sources
watch(
    () => props.type,
    () => {
        if (!poolSourceInfo(props.type, props.modelValue?.source ?? '')) {
            setSource(sources.value[0]!.value);
        }
    },
    { immediate: true },
);

const preview = ref<PoolPreview | null>(null);
const error = ref('');
let timer: ReturnType<typeof setTimeout> | null = null;
let seq = 0;
watch(
    () => [props.type, props.modelValue] as const,
    () => {
        const mine = ++seq;
        preview.value = null;
        error.value = '';
        emit('preview', null);
        if (timer) clearTimeout(timer);
        const pool = props.modelValue;
        // The count comes from the duels API: without the duels, the server checks on save
        if (!poolComplete(props.type, pool) || !store.canDuel) return;
        timer = setTimeout(async () => {
            try {
                const res = await api.previewPool(props.type, pool);
                if (mine !== seq) return;
                preview.value = res;
                emit('preview', res);
            } catch (e) {
                if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load';
            }
        }, 250);
    },
    { immediate: true, deep: true },
);
onBeforeUnmount(() => {
    seq++;
    if (timer) clearTimeout(timer);
});
</script>

<template>
    <div class="space-y-3">
        <div class="flex flex-wrap gap-1.5" role="group" aria-label="Taken from">
            <button
                v-for="s in sources"
                :key="s.value"
                type="button"
                class="rounded-lg border px-2.5 py-1.5 text-xs transition-colors"
                :class="
                    s.value === source
                        ? 'border-lava/50 bg-lava/10 text-lava'
                        : 'border-border text-dim hover:text-white'
                "
                :aria-pressed="s.value === source"
                @click="setSource(s.value)"
            >
                {{ s.label }}
            </button>
        </div>
        <DuelsEntityPicker
            v-if="info?.arg"
            :kind="info.arg"
            :type="type"
            :model-value="entity"
            @picked="
                update({
                    id: $event.uuid ? undefined : $event.id,
                    uuid: $event.uuid,
                    scope: undefined,
                })
            "
        />
        <div class="flex flex-wrap items-center gap-2 text-xs">
            <label class="text-dim flex items-center gap-2">
                Keep at most
                <input
                    type="number"
                    min="2"
                    :max="max"
                    :value="modelValue?.limit ?? ''"
                    :placeholder="String(max)"
                    class="border-border bg-void/80 focus:border-lava/40 w-20 rounded-md border px-2
                        py-1 text-xs text-white outline-none"
                    @change="setLimit(($event.target as HTMLInputElement).value)"
                />
            </label>
            <select
                :value="order"
                aria-label="Which ones to keep"
                class="border-border bg-void/80 rounded-md border px-2 py-1 text-xs text-white
                    outline-none"
                @change="setOrder(($event.target as HTMLSelectElement).value as PoolOrder)"
            >
                <option v-for="o in POOL_ORDERS" :key="o.value" :value="o.value" class="bg-panel">
                    {{ o.label }}
                </option>
            </select>
            <span v-if="error" class="text-lava">{{ error }}</span>
            <span v-else-if="preview" class="text-dim">
                {{ rankedCount(preview.items, type) }}
                <template v-if="preview.total > preview.items"> of {{ preview.total }}</template>
            </span>
        </div>
    </div>
</template>
