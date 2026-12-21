<script setup lang="ts">
import type { ItemPool, RankedType } from '~/types/duels';
import type { PlaylistVisibility } from '~/types/playlist';
import type { Tier, TierAutoBy } from '~/types/tierLists';

// A new tier list: its type, name and audience, its tiers, and the items to start with (none,
// or a pool, placed from the duel ranking when asked).
const props = defineProps<{ type?: RankedType; fromRanking?: boolean }>();
const emit = defineEmits<{ close: [] }>();

const store = useDuelsStore();
const api = useApiTierLists();
const router = useRouter();

const type = ref<RankedType>(props.type ?? 'scene');
const name = ref('');
const description = ref('');
const visibility = ref<PlaylistVisibility>('private');
const tiers = ref<Tier[]>((store.config?.default_tiers ?? []).map((t) => ({ ...t })));
const autoBy = ref<TierAutoBy>('share');
const withPool = ref(true);
const pool = ref<ItemPool | null>(props.fromRanking ? { source: 'ranked', order: 'top' } : null);
const fill = ref(true);
const showTiers = ref(false);
const saving = ref(false);
const error = ref('');

const ready = computed(
    () =>
        !!name.value.trim() &&
        !tiersProblem(tiers.value, autoBy.value) &&
        (!withPool.value || poolComplete(type.value, pool.value)),
);

async function create() {
    if (!ready.value || saving.value) return;
    saving.value = true;
    error.value = '';
    try {
        const list = await api.createTierList({
            item_type: type.value,
            name: name.value.trim(),
            description: description.value.trim(),
            visibility: visibility.value,
            tiers: tiers.value,
            auto_by: autoBy.value,
            ...(withPool.value ? { pool: pool.value, fill: fill.value } : {}),
        });
        // Not placed from the ranking: the items wait outside the tiers
        if (withPool.value && !fill.value && pool.value) {
            await api.addTierItems(list.uuid, { pool: pool.value });
        }
        await router.push(`/tier-lists/${list.uuid}`);
        emit('close');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to create the list';
    } finally {
        saving.value = false;
    }
}
const heading = 'text-dim mb-2 text-[11px] font-semibold tracking-wide uppercase';
</script>

<template>
    <DuelsModal
        title="New tier list"
        icon="heroicons:bars-3-bottom-left"
        wide
        @close="emit('close')"
    >
        <div class="space-y-5">
            <DuelsTypeTabs v-model="type" />
            <TierListsFields
                v-model:name="name"
                v-model:description="description"
                v-model:visibility="visibility"
            />
            <section>
                <h4 :class="heading">Items</h4>
                <label class="mb-3 flex items-center gap-2 text-xs text-white/80">
                    <UiToggle v-model="withPool" />
                    Start with items
                </label>
                <template v-if="withPool">
                    <DuelsPoolPicker
                        v-model="pool"
                        :type="type"
                        :max="store.config?.max_items_per_list ?? 500"
                    />
                    <label class="mt-3 flex items-center gap-2 text-xs text-white/80">
                        <UiToggle v-model="fill" />
                        Place them from my duel ranking
                    </label>
                    <p class="text-dim mt-1 text-[11px]">
                        Items without enough duels wait outside the tiers.
                    </p>
                </template>
            </section>
            <section>
                <button
                    type="button"
                    class="text-dim flex items-center gap-1 text-xs hover:text-white"
                    :aria-expanded="showTiers"
                    @click="showTiers = !showTiers"
                >
                    <Icon
                        :name="showTiers ? 'heroicons:chevron-down' : 'heroicons:chevron-right'"
                        size="13"
                    />
                    Tiers: {{ tiers.map((t) => t.name).join(', ') }}
                </button>
                <TierListsTierEditor
                    v-if="showTiers"
                    v-model:tiers="tiers"
                    v-model:auto-by="autoBy"
                    class="mt-3"
                />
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
                @click="create"
            >
                {{ saving ? 'Creating...' : 'Create' }}
            </button>
        </template>
    </DuelsModal>
</template>
