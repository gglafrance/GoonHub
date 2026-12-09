<script setup lang="ts">
// Pending invitations to collaborate on playlists (Playlists page): accept (the playlist joins
// the Collaborating tab) or decline. Hidden when there is none.
const store = usePlaylistInvitesStore();
const emit = defineEmits<{ accepted: [] }>();
const busy = ref<string | null>(null);
const error = ref('');

onMounted(() => store.refresh());

async function act(uuid: string, accept: boolean) {
    if (busy.value) return;
    busy.value = uuid;
    error.value = '';
    const ok = accept ? await store.accept(uuid) : await store.decline(uuid);
    busy.value = null;
    if (!ok) error.value = accept ? 'Failed to accept the invitation' : 'Failed to decline it';
    else if (accept) emit('accepted');
}
</script>

<template>
    <section
        v-if="store.invitations.length > 0"
        class="border-lava/20 bg-lava/5 mb-5 rounded-xl border p-3 sm:p-4"
        aria-label="Invitations"
    >
        <h2 class="mb-2 flex items-center gap-1.5 text-xs font-semibold text-white">
            <Icon name="heroicons:envelope" size="14" class="text-lava" />
            Invitations to collaborate
            <span class="bg-lava/20 text-lava rounded-full px-1.5 font-mono text-[10px]">
                {{ store.invitations.length }}
            </span>
        </h2>
        <p v-if="error" class="text-lava mb-2 text-[11px]">{{ error }}</p>
        <ul class="divide-border divide-y">
            <li
                v-for="inv in store.invitations"
                :key="inv.uuid"
                class="flex flex-wrap items-center gap-x-3 gap-y-2 py-2"
            >
                <SocialUserAvatar
                    v-if="inv.inviter"
                    :username="inv.inviter.username"
                    :display-name="inv.inviter.display_name"
                    :user-id="inv.inviter.id"
                    :avatar-version="inv.inviter.avatar_version"
                    size="sm"
                />
                <div class="min-w-0 flex-1">
                    <NuxtLink
                        :to="`/playlists/${inv.uuid}`"
                        class="hover:text-lava block truncate text-sm font-medium text-white"
                    >
                        {{ inv.name }}
                    </NuxtLink>
                    <p class="text-dim truncate text-[11px]">
                        {{
                            inv.inviter?.display_name || inv.inviter?.username || inv.owner.username
                        }}
                        invited you as
                        {{ inv.role === 'manager' ? 'a manager' : 'an editor' }}
                        <template v-if="inv.inviter && inv.inviter.id !== inv.owner.id">
                            (owner: {{ inv.owner.username }})
                        </template>
                        ·
                        <NuxtTime :datetime="inv.created_at" relative />
                    </p>
                </div>
                <div class="flex shrink-0 gap-1.5">
                    <button
                        type="button"
                        class="border-border text-dim hover:border-border-hover rounded-lg border
                            px-3 py-1.5 text-xs transition-all hover:text-white disabled:opacity-50"
                        :disabled="busy !== null"
                        @click="act(inv.uuid, false)"
                    >
                        Decline
                    </button>
                    <button
                        type="button"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs
                            font-semibold text-white transition-colors disabled:opacity-50"
                        :disabled="busy !== null"
                        @click="act(inv.uuid, true)"
                    >
                        Accept
                    </button>
                </div>
            </li>
        </ul>
    </section>
</template>
