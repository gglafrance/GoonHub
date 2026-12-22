<script setup lang="ts">
import type { SwipeConfig, SwipeSession, SwipeUser } from '~/types/swipe';

// People and settings of a session: invite, remove, more cards, end, delete (creator); leave
// (the others). The page runs the changes and shows their errors here.
const props = defineProps<{
    session: SwipeSession;
    config: SwipeConfig | null;
    busy: boolean;
    error: string;
}>();
const emit = defineEmits<{
    close: [];
    invite: [ids: number[]];
    remove: [userId: number];
    extend: [count: number];
    end: [];
    delete: [];
    leave: [];
}>();

const perms = useMyPermissions();
const guests = ref<SwipeUser[]>([]);
const inviting = ref(false);
const confirming = ref<'end' | 'delete' | 'leave' | null>(null);

const runs = computed(() => props.session.is_creator && props.session.running);
const seats = computed(
    () => (props.config?.max_participants ?? 0) - props.session.participants.length,
);
const canInvite = computed(() => runs.value && seats.value > 0 && perms.has('swipe:invite'));
const cardsLeft = computed(() => (props.config?.max_deck_size ?? 0) - props.session.cards);
const moreCards = computed(() => Math.min(cardsLeft.value, props.config?.default_deck_size ?? 0));
const canExtend = computed(() => runs.value && moreCards.value > 0 && perms.has('swipe:create'));

const CONFIRM = {
    end: { label: 'End session', text: 'Nobody can swipe anymore. The matches stay.' },
    delete: { label: 'Delete', text: 'The session and its matches are gone for everyone.' },
    leave: { label: 'Leave', text: 'You no longer see this session. The others go on.' },
} as const;

function confirm() {
    const what = confirming.value;
    confirming.value = null;
    if (what === 'end') emit('end');
    else if (what === 'delete') emit('delete');
    else if (what === 'leave') emit('leave');
}

function sendInvites() {
    emit(
        'invite',
        guests.value.map((g) => g.id),
    );
    guests.value = [];
    inviting.value = false;
}

const ACTION = `border-border text-white hover:bg-white/5 flex items-center gap-2 rounded-lg border
    px-3 py-2 text-xs font-medium transition-colors disabled:opacity-50`;
</script>

<template>
    <MatchDialog visible title="People and settings" @close="emit('close')">
        <MatchPeople :session="session" :removable="runs" @remove="emit('remove', $event)" />
        <div v-if="inviting" class="border-border mt-4 space-y-3 border-t pt-4">
            <MatchPeoplePicker v-model="guests" :max="seats" :session-id="session.id" />
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow w-full rounded-lg py-2 text-xs font-semibold
                    text-white transition-colors disabled:opacity-40"
                :disabled="!guests.length || busy"
                @click="sendInvites"
            >
                Invite
            </button>
        </div>
        <p class="text-dim mt-4 text-[11px]">
            {{
                session.rule === 'majority'
                    ? 'A match needs a yes from more than half of the people.'
                    : 'A match needs a yes from everybody.'
            }}
            Nobody ever sees who said no.
        </p>
        <div class="mt-4 flex flex-wrap gap-2">
            <button
                v-if="canInvite && !inviting"
                type="button"
                :class="ACTION"
                @click="inviting = true"
            >
                <Icon name="heroicons:user-plus" size="14" /> Invite
            </button>
            <button
                v-if="canExtend"
                type="button"
                :class="ACTION"
                :disabled="busy"
                @click="emit('extend', moreCards)"
            >
                <Icon name="heroicons:plus" size="14" /> {{ moreCards }} more cards
            </button>
            <button v-if="runs" type="button" :class="ACTION" @click="confirming = 'end'">
                <Icon name="heroicons:flag" size="14" /> End
            </button>
            <button
                v-if="session.is_creator"
                type="button"
                :class="ACTION"
                @click="confirming = 'delete'"
            >
                <Icon name="heroicons:trash" size="14" class="text-lava" /> Delete
            </button>
            <button v-else type="button" :class="ACTION" @click="confirming = 'leave'">
                <Icon name="heroicons:arrow-right-start-on-rectangle" size="14" /> Leave
            </button>
        </div>
        <div v-if="confirming" class="border-lava/30 bg-lava/5 mt-3 rounded-lg border p-3">
            <p class="text-xs text-white">{{ CONFIRM[confirming].text }}</p>
            <div class="mt-2 flex gap-2">
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-md px-3 py-1.5 text-[11px]
                        font-semibold text-white"
                    :disabled="busy"
                    @click="confirm"
                >
                    {{ CONFIRM[confirming].label }}
                </button>
                <button
                    type="button"
                    class="text-dim px-2 text-[11px] hover:text-white"
                    @click="confirming = null"
                >
                    Cancel
                </button>
            </div>
        </div>
        <p v-if="error" class="text-lava mt-3 text-[11px]" role="alert">{{ error }}</p>
    </MatchDialog>
</template>
