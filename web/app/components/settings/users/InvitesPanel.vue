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
    <div class="space-y-3">
        <SettingsNotice v-if="options && !options.enabled" tone="warning">
            Invites are off on this server (<code class="font-mono text-xs">invites.enabled</code>):
            none can be created nor used.
        </SettingsNotice>

        <div class="flex flex-wrap items-center gap-3">
            <UiSegmented
                v-if="options?.can_manage_all && options?.can_create"
                v-model="scope"
                :options="[
                    { value: 'mine', label: 'Mine' },
                    { value: 'all', label: 'Everyone' },
                ]"
                label="Whose invites"
            />
            <p
                v-if="options && options.max_active_per_user > 0 && !options.bypass_limits"
                class="text-dim text-[13px]"
            >
                {{ options.active_count }} of {{ options.max_active_per_user }} usable invites
            </p>
            <button
                v-if="canCreate"
                type="button"
                class="settings-button-primary ml-auto"
                @click="showCreate = true"
            >
                <Icon name="heroicons:plus" size="16" />
                New invite
            </button>
        </div>

        <SettingsLoading v-if="loading && invites.length === 0" />
        <p
            v-else-if="invites.length === 0"
            class="settings-panel text-dim py-8 text-center text-[13px]"
        >
            No invite yet.
        </p>
        <div v-else class="settings-panel divide-border divide-y">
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

        <SettingsJobsPager
            v-if="totalPages > 1"
            :page="page"
            :total-pages="totalPages"
            :total="total"
            @prev="page--"
            @next="page++"
        />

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
