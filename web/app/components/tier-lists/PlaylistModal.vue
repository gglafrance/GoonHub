<script setup lang="ts">
import type { TierList } from '~/types/tierLists';

// Makes a playlist from one or several tiers of a list of videos or markers, best first.
const props = defineProps<{ list: TierList }>();
const emit = defineEmits<{ close: [] }>();
const { groups } = useTierListEditorContext();
const api = useApiTierLists();
const router = useRouter();

const count = (key: string) => groups.value.get(key)?.length ?? 0;
const filled = computed(() => props.list.tiers.filter((t) => count(t.key) > 0));
const chosen = ref<Set<string>>(new Set(filled.value.slice(0, 1).map((t) => t.key)));
const defaultName = computed(
    () =>
        `${props.list.name} (${filled.value
            .filter((t) => chosen.value.has(t.key))
            .map((t) => t.name)
            .join(', ')})`,
);
const name = ref('');
const saving = ref(false);
const error = ref('');
const total = computed(() => [...chosen.value].reduce((n, key) => n + count(key), 0));

function toggle(key: string) {
    const next = new Set(chosen.value);
    if (!next.delete(key)) next.add(key);
    chosen.value = next;
}
async function create() {
    if (!total.value || saving.value) return;
    saving.value = true;
    error.value = '';
    try {
        const playlist = await api.playlistFromTiers(
            props.list.uuid,
            filled.value.map((t) => t.key).filter((key) => chosen.value.has(key)),
            name.value.trim() || defaultName.value,
        );
        await router.push(`/playlists/${playlist.uuid}`);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to create the playlist';
        saving.value = false;
    }
}
</script>

<template>
    <DuelsModal title="Make a playlist" icon="heroicons:queue-list" @close="emit('close')">
        <p v-if="!filled.length" class="text-dim py-4 text-center text-xs">
            Nothing is placed in the tiers yet.
        </p>
        <template v-else>
            <div class="mb-3 space-y-1">
                <label
                    v-for="t in filled"
                    :key="t.key"
                    class="flex cursor-pointer items-center gap-2.5 rounded-md px-2 py-1.5 text-xs
                        text-white/80 hover:bg-white/5"
                >
                    <input
                        type="checkbox"
                        class="accent-lava"
                        :checked="chosen.has(t.key)"
                        @change="toggle(t.key)"
                    />
                    <TierListsTierChip :tier="t" />
                    <span class="text-dim ml-auto">
                        {{ rankedCount(count(t.key), list.item_type) }}
                    </span>
                </label>
            </div>
            <input
                v-model="name"
                type="text"
                maxlength="255"
                :placeholder="defaultName"
                aria-label="Name of the playlist"
                class="border-border bg-void/80 focus:border-lava/40 w-full rounded-lg border px-3
                    py-2 text-xs text-white outline-none placeholder:text-white/30"
            />
            <UiErrorAlert v-if="error" :message="error" class="mt-3" />
        </template>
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
                :disabled="!total || saving"
                @click="create"
            >
                {{ saving ? 'Creating...' : `Create with ${rankedCount(total, list.item_type)}` }}
            </button>
        </template>
    </DuelsModal>
</template>
