<script setup lang="ts">
import type { CreatedInvite, InviteOptions, InvitePermission } from '~/types/invites';

// Create an invite: uses, expiry, role and overrides (when allowed), note, preset username,
// friendship with the new account. The limits come from GET /invites/options.
const props = defineProps<{
    visible: boolean;
    options: InviteOptions;
}>();

const emit = defineEmits<{
    close: [];
    created: [result: CreatedInvite];
}>();

const { createInvite } = useApiInvites();

const uses = ref(1);
const unlimited = ref(false);
const expiryIndex = ref(0);
const role = ref('');
const permissions = ref<InvitePermission[]>([]);
const note = ref('');
const username = ref('');
const autoFriend = ref(true);
const loading = ref(false);
const error = ref('');

const presets = computed(() =>
    expiryPresets(props.options.max_expiry_seconds, props.options.bypass_limits),
);
const expiryOptions = computed(() => presets.value.map((p, i) => ({ value: i, label: p.label })));
const roleOptions = computed(() =>
    props.options.roles.map((r) => ({ value: r.name, label: r.name })),
);
const canUnlimited = computed(() => props.options.bypass_limits || props.options.max_uses <= 0);
const maxUses = computed(() =>
    props.options.bypass_limits || props.options.max_uses <= 0 ? 1_000_000 : props.options.max_uses,
);
const singleUse = computed(() => !unlimited.value && uses.value === 1);

watch(
    () => props.visible,
    (visible) => {
        if (!visible) return;
        error.value = '';
        uses.value = 1;
        unlimited.value = false;
        const def = defaultExpiryPreset(presets.value, props.options.default_expiry_seconds);
        expiryIndex.value = Math.max(0, presets.value.indexOf(def));
        role.value = props.options.default_role;
        permissions.value = [];
        note.value = '';
        username.value = '';
        autoFriend.value = props.options.can_auto_friend;
    },
    { immediate: true },
);

const submit = async () => {
    error.value = '';
    loading.value = true;
    try {
        const result = await createInvite({
            role: role.value,
            permissions: permissions.value,
            max_uses: unlimited.value ? null : uses.value,
            expires_in: presets.value[expiryIndex.value]?.seconds ?? null,
            note: note.value.trim(),
            username: singleUse.value ? username.value.trim() : '',
            auto_friend: autoFriend.value,
        });
        emit('created', result);
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to create the invite';
    } finally {
        loading.value = false;
    }
};

const inputClass = `border-border bg-void/80 placeholder-dim/50 focus:border-lava/40
    focus:ring-lava/20 w-full rounded-lg border px-3.5 py-2.5 text-sm text-white transition-all
    focus:ring-1 focus:outline-none disabled:opacity-50`;
const labelClass = 'text-dim mb-1.5 block text-[11px] font-medium tracking-wider uppercase';
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 px-4
                backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <div
                class="glass-panel border-border max-h-[90svh] w-full max-w-md overflow-y-auto
                    border p-6"
            >
                <h3 class="mb-4 text-sm font-semibold text-white">New invite</h3>
                <div
                    v-if="error"
                    class="border-lava/20 bg-lava/5 text-lava mb-3 rounded-lg border px-3 py-2
                        text-xs"
                >
                    {{ error }}
                </div>
                <form class="space-y-3" @submit.prevent="submit">
                    <div class="grid grid-cols-2 gap-3">
                        <div>
                            <label :class="labelClass">Uses</label>
                            <input
                                v-model.number="uses"
                                type="number"
                                min="1"
                                :max="maxUses"
                                :disabled="unlimited"
                                :class="inputClass"
                            />
                            <label
                                v-if="canUnlimited"
                                class="text-dim mt-1.5 flex items-center gap-1.5 text-[11px]"
                            >
                                <input v-model="unlimited" type="checkbox" class="accent-lava" />
                                Unlimited
                            </label>
                            <p v-else class="text-dim mt-1 text-[10px]">At most {{ maxUses }}.</p>
                        </div>
                        <div>
                            <label :class="labelClass">Expires after</label>
                            <UiSelectMenu
                                :model-value="expiryIndex"
                                :options="expiryOptions"
                                @update:model-value="expiryIndex = Number($event)"
                            />
                        </div>
                    </div>

                    <div>
                        <label :class="labelClass">Role of the new accounts</label>
                        <UiSelectMenu
                            v-if="options.can_grant_roles && roleOptions.length > 1"
                            :model-value="role"
                            :options="roleOptions"
                            @update:model-value="role = String($event)"
                        />
                        <p v-else class="text-muted text-xs">{{ role }}</p>
                    </div>

                    <SettingsUsersInvitePermissionsPicker
                        v-if="options.can_grant_permissions"
                        v-model="permissions"
                        :options="options.permissions"
                    />

                    <div v-if="singleUse">
                        <label :class="labelClass">Username (optional)</label>
                        <input
                            v-model="username"
                            type="text"
                            maxlength="64"
                            :class="inputClass"
                            placeholder="Let them choose"
                            autocapitalize="none"
                            spellcheck="false"
                        />
                        <p class="text-dim mt-1 text-[10px]">
                            Set it to give the account this username.
                        </p>
                    </div>

                    <div>
                        <label :class="labelClass">Note (only for you)</label>
                        <input
                            v-model="note"
                            type="text"
                            maxlength="200"
                            :class="inputClass"
                            placeholder="e.g. for Alex"
                        />
                    </div>

                    <div
                        v-if="options.can_auto_friend"
                        class="flex items-center justify-between gap-3"
                    >
                        <div>
                            <div class="text-xs text-white">Become friends</div>
                            <div class="text-dim text-[10px]">
                                You and each new account become friends.
                            </div>
                        </div>
                        <UiToggle v-model="autoFriend" />
                    </div>

                    <div class="flex justify-end gap-2 pt-2">
                        <button
                            type="button"
                            class="text-dim rounded-lg px-3 py-1.5 text-xs transition-colors
                                hover:text-white"
                            @click="emit('close')"
                        >
                            Cancel
                        </button>
                        <button
                            type="submit"
                            :disabled="loading || (!unlimited && (!uses || uses < 1))"
                            class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                                font-semibold text-white transition-all disabled:opacity-40"
                        >
                            {{ loading ? 'Creating...' : 'Create invite' }}
                        </button>
                    </div>
                </form>
            </div>
        </div>
    </Teleport>
</template>
