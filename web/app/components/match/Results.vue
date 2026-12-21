<script setup lang="ts">
import type { SwipeMatch, SwipeSession } from '~/types/swipe';

// The matches, best first, and what to do with them. Nothing chosen means all of them.
const props = defineProps<{ session: SwipeSession; matches: SwipeMatch[]; together: boolean }>();
const emit = defineEmits<{ dialog: [open: boolean] }>();

const chosen = ref<Set<number>>(new Set());
const watching = ref(false);

const picked = computed(() => {
    const ids = props.matches.map((m) => m.scene.id);
    const some = ids.filter((id) => chosen.value.has(id));
    return some.length ? some : ids;
});

function toggle(id: number) {
    const next = new Set(chosen.value);
    if (!next.delete(id)) next.add(id);
    chosen.value = next;
}
watch(watching, (open) => emit('dialog', open));
</script>

<template>
    <div class="flex min-h-0 flex-col gap-3">
        <MatchRoomBanner v-if="session.room" :session-id="session.id" :room="session.room" />
        <p v-if="!matches.length" class="text-dim py-8 text-center text-xs">
            {{
                session.running
                    ? 'No match yet. They show up here as soon as you agree on a video.'
                    : 'This session ended without a match.'
            }}
        </p>
        <template v-else>
            <ul class="min-h-0 flex-1 space-y-3 overflow-y-auto pr-1">
                <MatchResultRow
                    v-for="m in matches"
                    :key="m.scene.id"
                    :match="m"
                    :selected="chosen.has(m.scene.id)"
                    @toggle="toggle(m.scene.id)"
                />
            </ul>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow flex w-full shrink-0 items-center justify-center
                    gap-2 rounded-lg px-4 py-2.5 text-xs font-semibold text-white transition-colors"
                @click="watching = true"
            >
                <Icon name="heroicons:play-solid" size="14" />
                {{ together ? 'Watch or save' : 'Save' }}
                {{ chosen.size ? `(${picked.length})` : picked.length > 1 ? 'all' : '' }}
            </button>
        </template>
        <MatchWatchDialog
            v-if="watching"
            :session="session"
            :scene-ids="picked"
            :together="together"
            @close="watching = false"
        />
    </div>
</template>
