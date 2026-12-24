<script setup lang="ts">
import type { AdminUser } from '~/types/admin';
import type { RoleSummary } from '~/types/permissions';

const props = defineProps<{
    visible: boolean;
    user: AdminUser | null;
    roles: RoleSummary[];
}>();

const emit = defineEmits<{
    close: [];
    updated: [];
}>();

const { updateUserRole } = useApiAdmin();

const roleValue = ref('');
const loading = ref(false);
const error = ref('');

const roleOptions = computed(() => props.roles.map((r) => ({ value: r.name, label: r.name })));

// Reset to the user's role on each opening
watch(
    () => [props.visible, props.user] as const,
    ([visible, u]) => {
        if (visible && u) roleValue.value = u.role;
    },
    { immediate: true },
);

const handleSubmit = async () => {
    if (!props.user) return;
    error.value = '';
    loading.value = true;
    try {
        await updateUserRole(props.user.id, roleValue.value);
        emit('updated');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to update role';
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
                <h3 class="mb-4 text-base font-semibold text-white">
                    Role of {{ user?.username }}
                </h3>
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />
                <form class="space-y-3" @submit.prevent="handleSubmit">
                    <div>
                        <label class="mb-1.5 block text-[13px] text-white/80"> Role </label>
                        <UiSelectMenu
                            :model-value="roleValue"
                            :options="roleOptions"
                            @update:model-value="roleValue = String($event)"
                        />
                    </div>
                    <div class="flex justify-end gap-2 pt-2">
                        <button type="button" class="settings-button" @click="handleClose">
                            Cancel
                        </button>
                        <button
                            type="submit"
                            :disabled="loading || roleValue === user?.role"
                            class="settings-button-primary"
                        >
                            Update
                        </button>
                    </div>
                </form>
            </div>
        </div>
    </Teleport>
</template>
