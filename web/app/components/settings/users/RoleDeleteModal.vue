<script setup lang="ts">
import type { RoleSummary } from '~/types/permissions';

// Delete confirmation of a role. The API refuses system roles and roles still held by users.
const props = defineProps<{
    visible: boolean;
    role: RoleSummary | null;
}>();

const emit = defineEmits<{
    close: [];
    deleted: [];
}>();

const { deleteRole } = useApiAdmin();

const loading = ref(false);
const error = ref('');

// Why the deletion will be refused, shown before trying
const blocker = computed(() => {
    const role = props.role;
    if (!role) return '';
    if (role.is_system) return 'This is a built-in role: it cannot be deleted.';
    if (role.user_count > 0) {
        const users = role.user_count === 1 ? '1 user has' : `${role.user_count} users have`;
        return `${users} this role: give them another role first.`;
    }
    return '';
});

watch(
    () => props.visible,
    () => {
        error.value = '';
    },
);

const handleDelete = async () => {
    if (!props.role) return;
    error.value = '';
    loading.value = true;
    try {
        await deleteRole(props.role.id);
        emit('deleted');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to delete the role';
    } finally {
        loading.value = false;
    }
};
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <div class="border-border bg-panel w-full max-w-sm rounded-xl border p-5 shadow-2xl">
                <h3 class="mb-2 text-base font-semibold text-white">Delete the role</h3>
                <p class="text-dim mb-3 text-[13px]">
                    Delete the role <span class="text-white">{{ role?.name }}</span
                    >? Roles that inherit from it lose it as a parent.
                </p>
                <SettingsNotice v-if="blocker" tone="warning" :message="blocker" class="mb-4" />
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />
                <div class="flex justify-end gap-2">
                    <button class="settings-button" @click="emit('close')">Cancel</button>
                    <button
                        :disabled="loading || !!blocker"
                        class="settings-button-danger"
                        @click="handleDelete"
                    >
                        Delete
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
