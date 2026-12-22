<script setup lang="ts">
import type { SwipeRoom } from '~/types/swipe';

// The Goon2gether room opened from the matches of the session.
const props = defineProps<{ sessionId: string; room: SwipeRoom }>();

const { joinRoom } = useApiSwipe();
const joining = ref(false);
const error = ref('');

async function join() {
    if (joining.value) return;
    joining.value = true;
    error.value = '';
    try {
        if (!props.room.is_member) await joinRoom(props.sessionId);
        await navigateTo(`/together/${props.room.lobby_id}`);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to join the room';
    } finally {
        joining.value = false;
    }
}
</script>

<template>
    <div class="border-lava/30 bg-lava/10 rounded-lg border px-3 py-2.5">
        <div class="flex items-center gap-3">
            <Icon name="heroicons:user-group" size="16" class="text-lava shrink-0" />
            <div class="min-w-0 flex-1">
                <div class="truncate text-xs font-semibold text-white">Watching together</div>
                <div class="text-dim text-[11px]">{{ room.online_count }} online</div>
            </div>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-md px-3 py-1.5 text-[11px] font-semibold
                    text-white transition-colors disabled:opacity-50"
                :disabled="joining"
                @click="join"
            >
                {{ room.is_member ? 'Open' : 'Join' }}
            </button>
        </div>
        <p v-if="error" class="text-lava mt-1.5 text-[11px]">{{ error }}</p>
    </div>
</template>
