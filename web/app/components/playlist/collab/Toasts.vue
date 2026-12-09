<script setup lang="ts">
// Toasts of new invitations to collaborate on a playlist (playlist:invited), with Accept and
// a link to the playlist. Shown above the mobile tab bar like the message toasts.
const store = usePlaylistInvitesStore();
const router = useRouter();
const busy = ref<string | null>(null);

const roleLabel = (role: string) => (role === 'manager' ? 'a manager' : 'an editor');

async function accept(uuid: string, id: number) {
    if (busy.value) return;
    busy.value = uuid;
    const ok = await store.accept(uuid);
    busy.value = null;
    store.dismissToast(id);
    if (ok) router.push(`/playlists/${uuid}`);
}
</script>

<template>
    <Teleport to="body">
        <div
            class="pointer-events-none fixed right-4 bottom-[calc(1rem+var(--app-bottom-clear))]
                z-[60] flex w-80 max-w-[calc(100vw-2rem)] flex-col gap-2"
        >
            <TransitionGroup
                enter-from-class="translate-y-2 opacity-0"
                leave-to-class="opacity-0"
                enter-active-class="transition duration-200"
                leave-active-class="transition duration-200"
            >
                <div
                    v-for="t in store.toasts"
                    :key="t.id"
                    class="border-border bg-panel/95 pointer-events-auto flex items-start gap-2.5
                        rounded-lg border px-3 py-2.5 shadow-2xl backdrop-blur-md"
                    role="status"
                >
                    <SocialUserAvatar
                        v-if="t.invitation.inviter"
                        :username="t.invitation.inviter.username"
                        :display-name="t.invitation.inviter.display_name"
                        :user-id="t.invitation.inviter.id"
                        :avatar-version="t.invitation.inviter.avatar_version"
                        size="xs"
                    />
                    <Icon
                        v-else
                        name="heroicons:user-group"
                        size="15"
                        class="text-lava mt-0.5 shrink-0"
                    />
                    <div class="min-w-0 flex-1">
                        <div class="text-xs text-white">
                            <span class="font-semibold">
                                {{
                                    t.invitation.inviter?.display_name ||
                                    t.invitation.inviter?.username ||
                                    t.invitation.owner.username
                                }}
                            </span>
                            invited you to edit
                        </div>
                        <NuxtLink
                            :to="`/playlists/${t.invitation.uuid}`"
                            class="hover:text-lava block truncate text-xs font-semibold text-white"
                            @click="store.dismissToast(t.id)"
                        >
                            {{ t.invitation.name }}
                        </NuxtLink>
                        <div class="text-dim text-[11px]">
                            as {{ roleLabel(t.invitation.role) }}
                        </div>
                        <div class="mt-1.5 flex gap-1.5">
                            <button
                                type="button"
                                class="bg-lava hover:bg-lava-glow rounded-md px-2.5 py-1 text-[11px]
                                    font-semibold text-white transition-colors disabled:opacity-50"
                                :disabled="busy === t.invitation.uuid"
                                @click="accept(t.invitation.uuid, t.id)"
                            >
                                Accept
                            </button>
                            <NuxtLink
                                to="/playlists?owner=collab"
                                class="text-dim rounded-md px-2 py-1 text-[11px] transition-colors
                                    hover:text-white"
                                @click="store.dismissToast(t.id)"
                            >
                                Later
                            </NuxtLink>
                        </div>
                    </div>
                    <button
                        class="text-dim shrink-0 hover:text-white"
                        title="Dismiss"
                        @click="store.dismissToast(t.id)"
                    >
                        <Icon name="heroicons:x-mark" size="12" />
                    </button>
                </div>
            </TransitionGroup>
        </div>
    </Teleport>
</template>
