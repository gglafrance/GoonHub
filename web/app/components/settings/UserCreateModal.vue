<script setup lang="ts">
import type { RoleSummary } from '~/types/permissions';

const props = defineProps<{
    visible: boolean;
    roles: RoleSummary[];
}>();

const emit = defineEmits<{
    close: [];
    created: [];
}>();

const { createUser } = useApiAdmin();

const username = ref('');
const password = ref('');
const role = ref('');

const roleOptions = computed(() => props.roles.map((r) => ({ value: r.name, label: r.name })));

// Default role on opening (the roles may load after the modal is mounted)
watch(
    () => [props.visible, props.roles] as const,
    ([visible]) => {
        if (visible && !props.roles.some((r) => r.name === role.value)) {
            role.value = defaultRoleName(props.roles);
        }
    },
    { immediate: true },
);
const loading = ref(false);
const error = ref('');

const handleSubmit = async () => {
    error.value = '';
    loading.value = true;
    try {
        await createUser(username.value, password.value, role.value);
        username.value = '';
        password.value = '';
        role.value = defaultRoleName(props.roles);
        emit('created');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to create user';
    } finally {
        loading.value = false;
    }
};

const handleClose = () => {
    error.value = '';
    emit('close');
};
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="handleClose"
        >
            <div class="border-border bg-panel w-full max-w-sm rounded-xl border p-5 shadow-2xl">
                <h3 class="mb-4 text-base font-semibold text-white">Create a user</h3>
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />
                <form class="space-y-3" @submit.prevent="handleSubmit">
                    <div>
                        <label class="mb-1.5 block text-[13px] text-white/80"> Username </label>
                        <input
                            v-model="username"
                            type="text"
                            autocomplete="username"
                            class="settings-input w-full"
                            placeholder="Username"
                        />
                    </div>
                    <div>
                        <label class="mb-1.5 block text-[13px] text-white/80"> Password </label>
                        <input
                            v-model="password"
                            type="password"
                            autocomplete="new-password"
                            class="settings-input w-full"
                            placeholder="At least 6 characters"
                        />
                    </div>
                    <div>
                        <label class="mb-1.5 block text-[13px] text-white/80"> Role </label>
                        <UiSelectMenu
                            :model-value="role"
                            :options="roleOptions"
                            @update:model-value="role = String($event)"
                        />
                    </div>
                    <div class="flex justify-end gap-2 pt-2">
                        <button type="button" class="settings-button" @click="handleClose">
                            Cancel
                        </button>
                        <button
                            type="submit"
                            :disabled="loading || !username || !password || !role"
                            class="settings-button-primary"
                        >
                            Create
                        </button>
                    </div>
                </form>
            </div>
        </div>
    </Teleport>
</template>
