<script setup lang="ts">
import type SessionsPanel from '~/components/settings/account/Sessions.vue';

const { changePassword, changeUsername } = useApi();
const authStore = useAuthStore();
const perms = useMyPermissions();
const { message, error, clearMessages } = useSettingsMessage();
const sessionsPanel = ref<InstanceType<typeof SessionsPanel> | null>(null);

const newUsername = ref(authStore.user?.username ?? '');
const usernameChanged = computed(
    () => !!newUsername.value && newUsername.value !== authStore.user?.username,
);
const currentPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');
const accountLoading = ref(false);

const handleChangeUsername = async () => {
    clearMessages();
    if (!newUsername.value || newUsername.value.length < 3) {
        error.value = 'Username must be at least 3 characters';
        return;
    }
    accountLoading.value = true;
    try {
        await changeUsername(newUsername.value);
        message.value = 'Username changed';
        authStore.user!.username = newUsername.value;
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to change username';
    } finally {
        accountLoading.value = false;
    }
};

const handleChangePassword = async () => {
    clearMessages();
    if (!currentPassword.value || !newPassword.value) {
        error.value = 'Fill in the current and the new password';
        return;
    }
    if (newPassword.value !== confirmPassword.value) {
        error.value = 'The new passwords do not match';
        return;
    }
    if (newPassword.value.length < 6) {
        error.value = 'The new password must be at least 6 characters';
        return;
    }
    accountLoading.value = true;
    try {
        await changePassword(currentPassword.value, newPassword.value);
        // the server signs the other sessions out (docs/SESSIONS.md)
        message.value = 'Password changed. Your other sessions were signed out.';
        void sessionsPanel.value?.reload();
        currentPassword.value = '';
        newPassword.value = '';
        confirmPassword.value = '';
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to change password';
    } finally {
        accountLoading.value = false;
    }
};
</script>

<template>
    <div class="space-y-9">
        <SettingsNotice v-if="message" tone="success" :message="message" />
        <SettingsNotice v-if="error" tone="error" :message="error" />

        <SettingsSection title="Username">
            <form @submit.prevent="handleChangeUsername">
                <SettingsText
                    v-model="newUsername"
                    label="Username"
                    hint="At least 3 characters. You sign in with it."
                    autocomplete="username"
                    :disabled="accountLoading"
                >
                    <button
                        type="submit"
                        class="settings-button"
                        :disabled="accountLoading || !usernameChanged"
                    >
                        Rename
                    </button>
                </SettingsText>
            </form>
        </SettingsSection>

        <SettingsSection title="Password" description="Changing it signs out your other devices.">
            <form class="divide-border divide-y" @submit.prevent="handleChangePassword">
                <input
                    type="text"
                    :value="authStore.user?.username"
                    autocomplete="username"
                    class="hidden"
                    aria-hidden="true"
                    tabindex="-1"
                />
                <SettingsText
                    v-model="currentPassword"
                    label="Current password"
                    type="password"
                    autocomplete="current-password"
                    :disabled="accountLoading"
                />
                <SettingsText
                    v-model="newPassword"
                    label="New password"
                    hint="At least 6 characters."
                    type="password"
                    autocomplete="new-password"
                    :disabled="accountLoading"
                />
                <SettingsText
                    v-model="confirmPassword"
                    label="New password again"
                    type="password"
                    autocomplete="new-password"
                    :disabled="accountLoading"
                />
                <div class="flex justify-end px-4 py-3 sm:px-5">
                    <button
                        type="submit"
                        class="settings-button"
                        :disabled="
                            accountLoading || !currentPassword || !newPassword || !confirmPassword
                        "
                    >
                        Change password
                    </button>
                </div>
            </form>
        </SettingsSection>

        <SettingsAccountSessions v-if="perms.has('sessions:view_own')" ref="sessionsPanel" />
    </div>
</template>
