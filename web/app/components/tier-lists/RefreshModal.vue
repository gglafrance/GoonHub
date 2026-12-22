<script setup lang="ts">
import type { TierList, TierRefresh } from '~/types/tierLists';

// Fills the list from the duel ranking: shows every change first, applies it on demand. What
// was placed by hand stays.
const props = defineProps<{ list: TierList }>();
const emit = defineEmits<{ close: []; settings: [] }>();
const editor = useTierListEditorContext();
const api = useApiTierLists();

const plan = ref<TierRefresh | null>(null);
const loading = ref(true);
const applying = ref(false);
const error = ref('');
const notice = ref('');

async function load() {
    loading.value = true;
    error.value = '';
    try {
        plan.value = await api.previewTierRefresh(props.list.uuid);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load';
    } finally {
        loading.value = false;
    }
}
onMounted(load);

async function apply() {
    if (!plan.value?.moves.length || applying.value) return;
    applying.value = true;
    error.value = '';
    notice.value = '';
    try {
        await api.applyTierRefresh(props.list.uuid, plan.value.hash);
        await editor.load();
        emit('close');
    } catch (e) {
        if ((e as { status?: number } | null)?.status === 409) {
            await load();
            notice.value = 'The list or the ranking changed: here is what a refresh does now.';
        } else {
            error.value = e instanceof Error ? e.message : 'Failed to refresh';
        }
    } finally {
        applying.value = false;
    }
}
const tierOf = (key: string) => props.list.tiers.find((t) => t.key === key);
const shown = computed(() => plan.value?.moves.slice(0, 200) ?? []);
</script>

<template>
    <DuelsModal title="Refresh from my ranking" icon="heroicons:arrow-path" @close="emit('close')">
        <UiErrorAlert v-if="error" :message="error" class="mb-3" />
        <p v-if="notice" class="mb-3 text-xs text-white">{{ notice }}</p>
        <div v-if="loading" class="flex justify-center py-8"><LoadingSpinner /></div>
        <template v-else-if="plan">
            <p class="mb-1 text-xs text-white">{{ refreshSummary(plan.moves) }}.</p>
            <p class="text-dim mb-3 text-[11px]">
                Items placed by hand stay where they are.
                <template v-if="plan.unranked">
                    {{ rankedCount(plan.unranked, list.item_type) }} without enough duels.
                </template>
                <template v-if="plan.skipped">
                    {{ rankedCount(plan.skipped, list.item_type) }} did not fit in the list.
                </template>
            </p>
            <ul class="divide-border divide-y">
                <li
                    v-for="m in shown"
                    :key="m.item.id"
                    class="flex items-center gap-2 py-1.5 text-xs"
                >
                    <span class="min-w-0 flex-1 truncate text-white">
                        {{ m.item.name || 'Untitled' }}
                    </span>
                    <span v-if="m.added" class="text-emerald text-[11px]">new</span>
                    <TierListsTierChip v-else :tier="tierOf(m.from)" />
                    <Icon name="heroicons:arrow-right" size="11" class="text-dim" />
                    <span v-if="m.removed" class="text-lava text-[11px]">removed</span>
                    <TierListsTierChip v-else :tier="tierOf(m.to)" />
                </li>
            </ul>
            <p v-if="plan.moves.length > shown.length" class="text-dim mt-2 text-[11px]">
                and {{ plan.moves.length - shown.length }} more
            </p>
        </template>
        <template #footer>
            <button
                type="button"
                class="text-dim mr-auto text-xs hover:text-white"
                @click="emit('settings')"
            >
                Boundaries and source
            </button>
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
                :disabled="!plan?.moves.length || applying || loading"
                @click="apply"
            >
                {{ applying ? 'Applying...' : 'Apply' }}
            </button>
        </template>
    </DuelsModal>
</template>
