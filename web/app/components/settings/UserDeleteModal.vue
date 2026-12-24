<script setup lang="ts">
import type { AdminUser } from '~/types/admin';

const props = defineProps<{
    visible: boolean;
    user: AdminUser | null;
}>();

const emit = defineEmits<{
    close: [];
    deleted: [];
}>();

const { deleteUser } = useApi();

const loading = ref(false);
const error = ref('');

const handleDelete = async () => {
    if (!props.user) return;
    error.value = '';
    loading.value = true;
    try {
        await deleteUser(props.user.id);
        emit('deleted');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to delete user';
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
                <h3 class="mb-2 text-base font-semibold text-white">Delete the user</h3>
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />
                <p class="text-dim mb-4 text-[13px]">
                    Are you sure you want to delete
                    <span class="text-white">{{ user?.username }}</span
                    >? This action cannot be undone.
                </p>
                <div class="flex justify-end gap-2">
                    <button class="settings-button" @click="handleClose">Cancel</button>
                    <button
                        :disabled="loading"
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
