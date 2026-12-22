<script setup lang="ts">
import type { ItemPool } from '~/types/duels';
import type { TierList } from '~/types/tierLists';

// Settings of a tier list: name, audience, tiers and their boundaries, and what the automatic
// filling takes its items from (docs/TIER_LISTS.md, "Automatic filling").
const props = defineProps<{ list: TierList }>();
const emit = defineEmits<{ close: []; saved: [] }>();
const editor = useTierListEditorContext();
const store = useDuelsStore();

const name = ref(props.list.name);
const description = ref(props.list.description);
const visibility = ref(props.list.visibility);
const tiers = ref(props.list.tiers.map((t) => ({ ...t })));
const autoBy = ref(props.list.auto_by);
const withPool = ref(!!props.list.pool);
const pool = ref<ItemPool | null>(props.list.pool ? { ...props.list.pool } : null);
const saving = ref(false);
const error = ref('');

const type = props.list.item_type;
const ready = computed(
    () =>
        !!name.value.trim() &&
        !tiersProblem(tiers.value, autoBy.value) &&
        (!withPool.value || poolComplete(type, pool.value)),
);
const removedWithItems = computed(() => {
    const kept = new Set(tiers.value.map((t) => t.key));
    return props.list.tiers
        .filter((t) => !kept.has(t.key))
        .reduce((n, t) => n + (editor.groups.value.get(t.key)?.length ?? 0), 0);
});

async function save() {
    if (!ready.value || saving.value) return;
    saving.value = true;
    error.value = '';
    try {
        await editor.update({
            name: name.value.trim(),
            description: description.value.trim(),
            visibility: visibility.value,
            tiers: tiers.value,
            auto_by: autoBy.value,
            ...(withPool.value && pool.value ? { pool: pool.value } : { clear_pool: true }),
        });
        emit('saved');
        emit('close');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save';
        // Changed in another tab: the board shows it, this form keeps what was typed
        if ((e as { status?: number } | null)?.status === 409) void editor.load();
    } finally {
        saving.value = false;
    }
}
const heading = 'text-dim mb-2 text-[11px] font-semibold tracking-wide uppercase';
</script>

<template>
    <DuelsModal title="Tier list settings" icon="heroicons:cog-6-tooth" wide @close="emit('close')">
        <div class="space-y-5">
            <TierListsFields
                v-model:name="name"
                v-model:description="description"
                v-model:visibility="visibility"
                :saved-visibility="list.visibility"
            />
            <section>
                <h4 :class="heading">Tiers</h4>
                <TierListsTierEditor v-model:tiers="tiers" v-model:auto-by="autoBy" />
                <p v-if="removedWithItems" class="text-dim mt-2 text-xs">
                    {{ rankedCount(removedWithItems, type) }} of the removed tiers will go back to
                    "Not placed".
                </p>
            </section>
            <section>
                <h4 :class="heading">Automatic filling</h4>
                <label class="mb-3 flex items-center gap-2 text-xs text-white/80">
                    <UiToggle v-model="withPool" />
                    A refresh also adds the items of
                </label>
                <DuelsPoolPicker
                    v-if="withPool"
                    v-model="pool"
                    :type="type"
                    :max="store.config?.max_items_per_list ?? 500"
                />
                <p v-else class="text-dim text-[11px]">
                    A refresh only places the items already in the list.
                </p>
            </section>
            <UiErrorAlert v-if="error" :message="error" />
        </div>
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
                @click="save"
            >
                {{ saving ? 'Saving...' : 'Save' }}
            </button>
        </template>
    </DuelsModal>
</template>
