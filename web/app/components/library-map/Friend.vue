<script setup lang="ts">
import type { LibraryMapComparison, LibraryMapPerson } from '~/types/libraryMap';

// Comparison with a friend who shares their exploration: who to compare with, what the colours
// mean, and "Explore together" (a private Goon2gether room of scenes neither watched).
const props = defineProps<{
    /** User compared with, 0 for none */
    friend: number;
    comparison: LibraryMapComparison | null;
    path: string[];
}>();

const emit = defineEmits<{ select: [userId: number] }>();

const perms = useMyPermissions();
const store = useLibraryMapStore();
const api = useApiLibraryMap();

const people = ref<LibraryMapPerson[]>([]);
const loading = ref(true);
onMounted(async () => {
    try {
        people.value = (await api.fetchPeople()).people;
    } catch {
        // the picker stays empty
    } finally {
        loading.value = false;
    }
});

const nameOf = (p: LibraryMapPerson) => p.user.display_name || p.user.username;
const options = computed(() => [
    { value: 0, label: people.value.length ? 'Only my map' : 'Nobody shares their map yet' },
    ...people.value.map((p) => ({ value: p.user.id, label: nameOf(p) })),
]);
const person = computed(() => people.value.find((p) => p.user.id === props.friend) ?? null);
const personName = computed(() => (person.value ? nameOf(person.value) : 'your friend'));

const LEGEND = [
    { id: 'mine' as const, class: 'bg-lava/60', label: 'You know it better' },
    { id: 'theirs' as const, class: 'bg-sky-400/60', label: 'They know it better' },
    { id: 'both' as const, class: 'bg-emerald/60', label: 'Both alike' },
    { id: 'dark' as const, class: 'bg-surface', label: 'Dark for both' },
    { id: 'unknown' as const, class: 'library-map-unknown', label: 'Too small to tell' },
];

const canTogether = computed(() => perms.has('goon2gether:use') && perms.has('goon2gether:host'));
const confirming = ref(false);
const opening = ref(false);
const error = ref('');
watch(
    () => [props.friend, props.path.join()],
    () => (error.value = ''),
);

// Room opened while the invitation could not be sent
const uninvitedRoom = ref('');

const invite = async (lobbyId: string): Promise<boolean> => {
    try {
        const { results } = await useApiMessages().share(
            [props.friend],
            [{ kind: 'lobby', lobby_id: lobbyId }],
        );
        return results.every((r) => r.ok);
    } catch {
        return false;
    }
};

const exploreTogether = async () => {
    confirming.value = false;
    if (opening.value) return;
    opening.value = true;
    error.value = '';
    uninvitedRoom.value = '';
    try {
        const count = store.status?.expedition_default ?? 5;
        const { lobby } = await api.exploreTogether(props.friend, props.path, count);
        if (perms.has('messages:use') && !(await invite(lobby.id))) {
            // Their message policy, a block...: the room is open, the user decides
            uninvitedRoom.value = lobby.id;
            return;
        }
        await navigateTo(`/together/${lobby.id}`);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The room could not be opened';
    } finally {
        opening.value = false;
    }
};
</script>

<template>
    <div class="border-border bg-surface rounded-xl border px-3 py-2.5">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <label class="text-dim flex items-center gap-2 text-xs">
                <Icon name="heroicons:users" size="14" />
                Compare with
                <UiSelectMenu
                    :model-value="friend"
                    :options="options"
                    class="w-44"
                    @update:model-value="emit('select', Number($event))"
                />
            </label>
            <template v-if="friend">
                <p v-if="comparison?.overall" class="text-muted text-xs">
                    Here you have explored
                    <span class="text-white">{{ KNOWLEDGE_LABELS[comparison.overall.mine] }}</span
                    >, {{ personName }}
                    <span class="text-white">{{ KNOWLEDGE_LABELS[comparison.overall.theirs] }}</span
                    >.
                </p>
                <button
                    v-if="canTogether"
                    type="button"
                    class="border-border text-muted hover:border-lava/40 hover:text-lava ml-auto
                        flex h-8 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium
                        disabled:opacity-50"
                    :disabled="opening"
                    @click="confirming = true"
                >
                    <Icon name="heroicons:user-group" size="14" />
                    Explore together
                </button>
            </template>
            <p v-else-if="!loading && !people.length" class="text-dim text-xs">
                Friends appear here once they share their exploration. Share yours in
                <NuxtLink to="/settings?tab=privacy" class="hover:text-lava text-white underline">
                    Settings &gt; Privacy</NuxtLink
                >.
            </p>
        </div>
        <ul v-if="friend" class="text-dim mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[11px]">
            <li v-for="l in LEGEND" :key="l.id" class="flex items-center gap-1.5">
                <span class="border-border h-3 w-3 rounded-sm border" :class="l.class" />
                {{ l.label }}
            </li>
        </ul>
        <p v-if="error" class="text-lava mt-2 text-xs" role="alert">{{ error }}</p>
        <p v-if="uninvitedRoom" class="text-muted mt-2 text-xs" role="alert">
            The room is open, but {{ personName }} could not be invited by message.
            <NuxtLink :to="`/together/${uninvitedRoom}`" class="text-lava underline">
                Go to the room</NuxtLink
            >
            and send them its link.
        </p>

        <UiConfirmModal
            :visible="confirming"
            title="Explore together"
            confirm-label="Open the room"
            icon="heroicons:user-group"
            @close="confirming = false"
            @confirm="exploreTogether"
        >
            <p>
                Opens a private watch room with scenes neither you nor {{ personName }} watched{{
                    perms.has('messages:use') ? ', and invites them with a message' : ''
                }}.
            </p>
        </UiConfirmModal>
    </div>
</template>
