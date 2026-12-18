<script setup lang="ts">
// Invites panel of Settings > Users (docs/INVITES.md): one's own invites (invites:create) or
// everyone's (invites:manage_all), create, revoke, delete. Refreshed live when an account is
// created through an invite.
import type { CreatedInvite, Invite, InviteOptions } from '~/types/invites';

const emit = defineEmits<{
    message: [text: string];
    error: [text: string];
}>();

const { fetchInviteOptions, fetchInvites, revokeInvite, deleteInvite } = useApiInvites();

const options = ref<InviteOptions | null>(null);
const invites = ref<Invite[]>([]);
const total = ref(0);
const page = ref(1);
const limit = 20;
const loading = ref(false);
const scope = ref<'mine' | 'all'>('mine');

const showCreate = ref(false);
const created = ref<CreatedInvite | null>(null);
const toDelete = ref<Invite | null>(null);
const busyId = ref<number | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / limit)));
const canCreate = computed(() => !!options.value?.enabled && !!options.value?.can_create);

const loadList = async () => {
    loading.value = true;
    try {
        const data = await fetchInvites(scope.value, page.value, limit);
        invites.value = data.invites;
        total.value = data.total;
    } catch (e: unknown) {
        emit('error', e instanceof Error ? e.message : 'Failed to load invites');
    } finally {
        loading.value = false;
    }
};

const loadOptions = async () => {
    try {
        options.value = await fetchInviteOptions();
        // a manager without invites:create only has everyone's invites to look at
        if (!options.value.can_create && options.value.can_manage_all) scope.value = 'all';
    } catch (e: unknown) {
        emit('error', e instanceof Error ? e.message : 'Failed to load invite options');
    }
};

onMounted(async () => {
    await loadOptions();
    await loadList();
});

watch(scope, () => {
    page.value = 1;
    void loadList();
});
watch(page, () => void loadList());

let stopLive: (() => void) | null = null;
onMounted(() => {
    stopLive = onSSEEvent(INVITE_SSE_EVENT, () => void loadList());
});
onBeforeUnmount(() => stopLive?.());

const onCreated = (result: CreatedInvite) => {
    showCreate.value = false;
    created.value = result;
    if (scope.value === 'mine' || options.value?.can_manage_all) {
        page.value = 1;
        void loadList();
    }
    void loadOptions();
};

const revoke = async (invite: Invite) => {
    busyId.value = invite.id;
    try {
        await revokeInvite(invite.id);
        emit('message', 'Invite revoked');
        await loadList();
        void loadOptions();
    } catch (e: unknown) {
        emit('error', e instanceof Error ? e.message : 'Failed to revoke the invite');
    } finally {
        busyId.value = null;
    }
};

const confirmDelete = async () => {
    const invite = toDelete.value;
    toDelete.value = null;
    if (!invite) return;
    busyId.value = invite.id;
    try {
        await deleteInvite(invite.id);
        emit('message', 'Invite deleted');
        await loadList();
        void loadOptions();
    } catch (e: unknown) {
        emit('error', e instanceof Error ? e.message : 'Failed to delete the invite');
    } finally {
        busyId.value = null;
    }
};
</script>

<template>
    <div class="glass-panel p-5">
        <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
            <div>
                <h3 class="text-sm font-semibold text-white">Invites</h3>
                <p class="text-dim mt-0.5 text-[11px]">
                    Links that let someone create an account.
                    <template
                        v-if="options && options.max_active_per_user > 0 && !options.bypass_limits"
                    >
                        {{ options.active_count }} / {{ options.max_active_per_user }} usable.
                    </template>
                </p>
            </div>
            <div class="flex items-center gap-2">
                <div
                    v-if="options?.can_manage_all && options?.can_create"
                    class="border-border flex rounded-lg border p-0.5 text-[11px]"
                >
                    <button
                        v-for="s in ['mine', 'all'] as const"
                        :key="s"
                        class="rounded-md px-2.5 py-1 transition-colors"
                        :class="
                            scope === s ? 'bg-white/10 text-white' : 'text-dim hover:text-white'
                        "
                        @click="scope = s"
                    >
                        {{ s === 'mine' ? 'Mine' : 'Everyone' }}
                    </button>
                </div>
                <button
                    v-if="canCreate"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                        text-white transition-all"
                    @click="showCreate = true"
                >
                    <Icon name="heroicons:plus" size="12" class="mr-1 inline" />
                    New invite
                </button>
            </div>
        </div>

        <p
            v-if="options && !options.enabled"
            class="mb-3 rounded-lg border border-amber-400/20 bg-amber-400/5 px-3 py-2 text-[11px]
                text-amber-300"
        >
            Invites are disabled on this server (<code class="font-mono">invites.enabled</code>):
            none can be created nor used.
        </p>

        <div v-if="loading && invites.length === 0" class="flex justify-center py-6">
            <UiLoadingSpinner />
        </div>
        <p v-else-if="invites.length === 0" class="text-dim py-6 text-center text-xs">
            No invites yet.
        </p>
        <div v-else class="space-y-2">
            <SettingsUsersInviteRow
                v-for="invite in invites"
                :key="invite.id"
                :invite="invite"
                :show-creator="scope === 'all'"
                :busy="busyId === invite.id"
                @revoke="revoke(invite)"
                @delete="toDelete = invite"
            />
        </div>

        <div v-if="totalPages > 1" class="mt-3 flex items-center justify-end gap-2 text-[11px]">
            <button
                class="text-dim transition-colors hover:text-white disabled:opacity-30"
                :disabled="page <= 1"
                @click="page--"
            >
                Previous
            </button>
            <span class="text-dim">{{ page }} / {{ totalPages }}</span>
            <button
                class="text-dim transition-colors hover:text-white disabled:opacity-30"
                :disabled="page >= totalPages"
                @click="page++"
            >
                Next
            </button>
        </div>

        <SettingsUsersInviteCreateModal
            v-if="options"
            :visible="showCreate"
            :options="options"
            @close="showCreate = false"
            @created="onCreated"
        />
        <SettingsUsersInviteLinkModal :created="created" @close="created = null" />
        <UiConfirmModal
            :visible="toDelete !== null"
            title="Delete this invite?"
            confirm-label="Delete"
            icon="heroicons:trash"
            @close="toDelete = null"
            @confirm="confirmDelete"
        >
            The link stops working. The accounts already created through it are kept and keep who
            invited them.
        </UiConfirmModal>
    </div>
</template>
