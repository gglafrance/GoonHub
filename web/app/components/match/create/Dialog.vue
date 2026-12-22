<script setup lang="ts">
import type { SwipeConfig, SwipeRule, SwipeSourceKind, SwipeUser } from '~/types/swipe';

// Creation of a session in three steps: who, which videos, the details.
const props = defineProps<{ visible: boolean; config: SwipeConfig; preselect?: number | null }>();
const emit = defineEmits<{ close: [] }>();

const STEPS = ['People', 'Videos', 'Options'] as const;

const api = useApiSwipe();
const perms = useMyPermissions();

const step = ref(0);
const people = ref<SwipeUser[]>([]);
const kind = ref<SwipeSourceKind>('mix');
const searchUuid = ref('');
const playlistUuid = ref('');
const name = ref('');
const deckSize = ref(props.config.default_deck_size);
const minMinutes = ref(props.config.default_min_duration / 60);
const maxMinutes = ref(0);
const rule = ref<SwipeRule>('all');
const sendMessage = ref(true);
const saving = ref(false);
const error = ref('');

// A saved search or a playlist is already a choice of videos: no minimum on top of it
const fromList = computed(() => kind.value === 'search' || kind.value === 'playlist');
watch(fromList, (list) => {
    minMinutes.value = list ? 0 : props.config.default_min_duration / 60;
});

const canNext = computed(() => {
    if (step.value === 0) return people.value.length > 0;
    if (kind.value === 'search') return !!searchUuid.value;
    if (kind.value === 'playlist') return !!playlistUuid.value;
    return true;
});

const seconds = (minutes: number) => Math.round((Number(minutes) || 0) * 60);

async function create() {
    if (saving.value) return;
    saving.value = true;
    error.value = '';
    try {
        const session = await api.createSession({
            name: name.value.trim(),
            rule: people.value.length > 1 ? rule.value : 'all',
            participant_ids: people.value.map((p) => p.id),
            source: {
                kind: kind.value,
                saved_search_uuid: kind.value === 'search' ? searchUuid.value : undefined,
                playlist_uuid: kind.value === 'playlist' ? playlistUuid.value : undefined,
                min_duration: seconds(minMinutes.value),
                max_duration: seconds(maxMinutes.value),
            },
            deck_size: Number(deckSize.value) || props.config.default_deck_size,
            send_message: sendMessage.value,
        });
        await navigateTo(swipePath(session.id));
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to create the session';
    } finally {
        saving.value = false;
    }
}

const next = () => {
    if (step.value < STEPS.length - 1) step.value++;
    else void create();
};
</script>

<template>
    <MatchDialog :visible="visible" title="New Swipe Match" wide @close="emit('close')">
        <ol class="mb-4 flex gap-2" aria-label="Steps">
            <li
                v-for="(s, i) in STEPS"
                :key="s"
                class="flex-1 border-t-2 pt-1.5 text-[11px] font-medium"
                :class="i <= step ? 'border-lava text-white' : 'border-border text-dim'"
                :aria-current="i === step ? 'step' : undefined"
            >
                {{ s }}
            </li>
        </ol>
        <MatchPeoplePicker
            v-if="step === 0"
            v-model="people"
            :max="config.max_participants - 1"
            :preselect="preselect"
        />
        <MatchCreateSource
            v-else-if="step === 1"
            v-model:kind="kind"
            v-model:search-uuid="searchUuid"
            v-model:playlist-uuid="playlistUuid"
        />
        <MatchCreateOptions
            v-else
            v-model:name="name"
            v-model:deck-size="deckSize"
            v-model:min-minutes="minMinutes"
            v-model:max-minutes="maxMinutes"
            v-model:rule="rule"
            v-model:send-message="sendMessage"
            :people="people.length + 1"
            :max-deck="config.max_deck_size"
            :can-message="perms.has('messages:use')"
        />
        <p v-if="error" class="text-lava mt-3 text-[11px]" role="alert">{{ error }}</p>
        <template #footer>
            <button
                v-if="step > 0"
                type="button"
                class="text-dim px-2 py-2 text-xs transition-colors hover:text-white"
                @click="step--"
            >
                Back
            </button>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow ml-auto rounded-lg px-5 py-2 text-xs font-semibold
                    text-white transition-colors disabled:opacity-40"
                :disabled="!canNext || saving"
                @click="next"
            >
                {{ step < STEPS.length - 1 ? 'Next' : saving ? 'Creating...' : 'Start swiping' }}
            </button>
        </template>
    </MatchDialog>
</template>
