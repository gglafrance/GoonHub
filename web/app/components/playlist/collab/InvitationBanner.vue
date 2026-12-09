<script setup lang="ts">
import type { PlaylistCollaborator } from '~/types/playlist';

// Banner of the playlist page for a user invited to collaborate on it (pending): accept or
// decline right there.
const props = defineProps<{ uuid: string; invitation: PlaylistCollaborator }>();
const emit = defineEmits<{ answered: [accepted: boolean] }>();

const store = usePlaylistInvitesStore();
const perms = useMyPermissions();
const busy = ref(false);
const error = ref('');

async function answer(accept: boolean) {
    if (busy.value) return;
    busy.value = true;
    error.value = '';
    const ok = accept ? await store.accept(props.uuid) : await store.decline(props.uuid);
    busy.value = false;
    if (ok) emit('answered', accept);
    else error.value = 'Failed to answer the invitation';
}
</script>

<template>
    <div
        class="border-lava/30 bg-lava/10 mb-4 flex flex-wrap items-center gap-3 rounded-xl border
            px-4 py-3"
        role="status"
    >
        <Icon name="heroicons:user-plus" size="18" class="text-lava shrink-0" />
        <p class="min-w-0 flex-1 text-xs text-white">
            You are invited to collaborate on this playlist as
            <strong>{{ invitation.role === 'manager' ? 'a manager' : 'an editor' }}</strong
            >.
            <span v-if="error" class="text-lava ml-1">{{ error }}</span>
        </p>
        <div class="flex gap-1.5">
            <button
                type="button"
                class="border-border text-dim hover:border-border-hover rounded-lg border px-3
                    py-1.5 text-xs transition-all hover:text-white disabled:opacity-50"
                :disabled="busy"
                @click="answer(false)"
            >
                Decline
            </button>
            <button
                v-if="perms.has('playlists:collaborate')"
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white transition-colors disabled:opacity-50"
                :disabled="busy"
                @click="answer(true)"
            >
                Accept
            </button>
        </div>
    </div>
</template>
