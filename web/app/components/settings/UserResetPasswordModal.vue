<script setup lang="ts">
import type { AdminUser } from '~/types/admin';

const props = defineProps<{
    visible: boolean;
    user: AdminUser | null;
}>();

const emit = defineEmits<{
    close: [];
    reset: [];
}>();

const { resetUserPassword } = useApi();

const newPassword = ref('');
const loading = ref(false);
const error = ref('');

watch(
    () => props.visible,
    (v) => {
        if (v) {
            newPassword.value = '';
            error.value = '';
        }
    },
);

const handleSubmit = async () => {
    if (!props.user) return;
    if (newPassword.value.length < 6) {
        error.value = 'Password must be at least 6 characters';
        return;
    }
    error.value = '';
    loading.value = true;
    try {
        await resetUserPassword(props.user.id, newPassword.value);
        emit('reset');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to reset password';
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
                    New password of {{ user?.username }}
                </h3>
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />
                <form class="space-y-3" @submit.prevent="handleSubmit">
                    <input
                        type="text"
                        :value="user?.username"
                        autocomplete="username"
                        class="hidden"
                        aria-hidden="true"
                        tabindex="-1"
                    />
                    <div>
                        <label class="mb-1.5 block text-[13px] text-white/80"> New password </label>
                        <input
                            v-model="newPassword"
                            type="password"
                            autocomplete="new-password"
                            class="settings-input w-full"
                            placeholder="At least 6 characters"
                        />
                    </div>
                    <div class="flex justify-end gap-2 pt-2">
                        <button type="button" class="settings-button" @click="handleClose">
                            Cancel
                        </button>
                        <button
                            type="submit"
                            :disabled="loading || !newPassword"
                            class="settings-button-primary"
                        >
                            Reset
                        </button>
                    </div>
                </form>
            </div>
        </div>
    </Teleport>
</template>
