<script setup lang="ts">
import type { ItemPool, RankedType } from '~/types/duels';
import type { PickedItem } from '~/utils/picker';
import type { PoolEntity } from '~/components/duels/EntityPicker.vue';

// Adds items to a tier list, not placed yet: a whole pool, or chosen one by one (the search
// picker for the videos and markers, a searchable list for the actors and studios).
const props = defineProps<{ type: RankedType }>();
const emit = defineEmits<{ close: [] }>();
const editor = useTierListEditorContext();

const mode = ref<'pool' | 'pick'>('pool');
const pool = ref<ItemPool | null>(null);
const picked = ref<PoolEntity[]>([]);
const picker = ref(false);
const saving = ref(false);
const message = ref('');

const searchable = computed(() => props.type === 'scene' || props.type === 'marker');
const room = computed(() =>
    Math.max(0, (editor.list.value?.max_items ?? 0) - editor.items.value.length),
);
const listed = computed(() => editor.items.value.map((i) => i.id));
const ready = computed(() =>
    mode.value === 'pool' ? poolComplete(props.type, pool.value) : picked.value.length > 0,
);

async function add(what: { item_ids: number[] } | { pool: ItemPool }) {
    saving.value = true;
    message.value = '';
    const res = await editor.add(what);
    saving.value = false;
    if (!res) {
        message.value = editor.error.value;
        return;
    }
    if (res.added === 0) {
        message.value = 'They are all in the list already.';
        return;
    }
    emit('close');
}
function submit() {
    if (!ready.value || saving.value) return;
    if (mode.value === 'pool') void add({ pool: pool.value! });
    else void add({ item_ids: picked.value.map((p) => p.id!) });
}
function onPicked(items: PickedItem[]) {
    picker.value = false;
    void add({ item_ids: items.map((i) => (i.kind === 'scene' ? i.scene.id : i.marker.id)) });
}
function togglePicked(entity: PoolEntity) {
    const rest = picked.value.filter((p) => p.id !== entity.id);
    picked.value = rest.length === picked.value.length ? [...rest, entity] : rest;
}
const tab = (on: boolean) => [
    'rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors',
    on ? 'border-lava/50 bg-lava/10 text-lava' : 'border-border text-dim hover:text-white',
];
</script>

<template>
    <DuelsModal title="Add items" icon="heroicons:plus" wide @close="emit('close')">
        <div class="mb-4 flex flex-wrap items-center gap-1.5">
            <button type="button" :class="tab(mode === 'pool')" @click="mode = 'pool'">
                Several at once
            </button>
            <button
                type="button"
                :class="tab(mode === 'pick')"
                @click="
                    mode = 'pick';
                    picker = searchable;
                "
            >
                One by one
            </button>
            <span class="text-dim ml-auto text-[11px]">Room for {{ room }} more</span>
        </div>
        <DuelsPoolPicker
            v-if="mode === 'pool'"
            v-model="pool"
            :type="type"
            :max="editor.list.value?.max_items ?? 500"
        />
        <button
            v-else-if="searchable"
            type="button"
            class="border-border text-dim hover:border-lava/40 hover:text-lava w-full rounded-lg
                border border-dashed py-6 text-xs"
            @click="picker = true"
        >
            Search {{ rankedTypeInfo(type).unit }}
        </button>
        <template v-else>
            <DuelsEntityPicker
                :kind="type === 'studio' ? 'studio' : 'actor'"
                :type="type"
                model-value=""
                @picked="togglePicked"
            />
            <div v-if="picked.length" class="mt-3 flex flex-wrap gap-1.5">
                <button
                    v-for="p in picked"
                    :key="p.id"
                    type="button"
                    class="border-lava/40 bg-lava/10 text-lava flex items-center gap-1 rounded-md
                        border px-2 py-1 text-[11px]"
                    :title="`Remove ${p.name}`"
                    @click="togglePicked(p)"
                >
                    {{ p.name }}
                    <Icon name="heroicons:x-mark" size="11" />
                </button>
            </div>
        </template>
        <UiErrorAlert v-if="message" :message="message" class="mt-3" />
        <template #footer>
            <button
                type="button"
                class="text-dim px-3 py-1.5 text-xs hover:text-white"
                @click="emit('close')"
            >
                Cancel
            </button>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white disabled:opacity-50"
                :disabled="!ready || saving"
                @click="submit"
            >
                {{ saving ? 'Adding...' : 'Add' }}
            </button>
        </template>
    </DuelsModal>
    <PickerModal
        v-if="searchable"
        :visible="picker"
        :tabs="[type === 'scene' ? 'scenes' : 'markers']"
        multiple
        :max="room"
        :exclude="type === 'scene' ? { scenes: listed } : { markers: listed }"
        title="Add to the tier list"
        confirm-label="Add"
        @picked="onPicked"
        @close="picker = false"
    />
</template>
