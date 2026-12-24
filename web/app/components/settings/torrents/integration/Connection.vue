<script setup lang="ts">
// WebUI URL, credentials (the password is write-only) and the connection test.
import type {
    TorrentCategory,
    TorrentConnectionTest,
    TorrentSettingsUpdate,
    TorrentSettingsView,
} from '~/types/torrents';

const props = defineProps<{ view: TorrentSettingsView | null }>();
const form = defineModel<TorrentSettingsUpdate>('form', { required: true });
const password = defineModel<string>('password', { required: true });
const clearPassword = defineModel<boolean>('clearPassword', { required: true });
const emit = defineEmits<{ categories: [categories: TorrentCategory[]] }>();

const api = useApiTorrents();
const testing = ref(false);
const result = ref<TorrentConnectionTest | null>(null);
const testError = ref('');

async function test() {
    testing.value = true;
    result.value = null;
    testError.value = '';
    try {
        result.value = await api.testConnection({
            base_url: form.value.base_url,
            username: form.value.username,
            password: password.value,
        });
        if (result.value.categories) emit('categories', result.value.categories);
    } catch (e) {
        testError.value = e instanceof Error ? e.message : 'Test failed';
    } finally {
        testing.value = false;
    }
}

const passwordHint = computed(() => {
    if (props.view?.password_from_env) return 'Set by GOONHUB_QBITTORRENT_PASSWORD.';
    if (clearPassword.value) return 'The stored password is removed when you save.';
    if (props.view?.has_password) return 'Stored, never shown. Type to replace it.';
    return 'Not set.';
});
</script>

<template>
    <SettingsSection title="Connection">
        <SettingsText
            v-model="form.base_url"
            label="WebUI URL"
            placeholder="http://qbittorrent:8080"
        />
        <SettingsText v-model="form.username" label="Username" />
        <SettingsText
            v-model="password"
            label="Password"
            :hint="passwordHint"
            type="password"
            autocomplete="new-password"
            :disabled="view?.password_from_env"
        >
            <button
                v-if="view?.has_password && !view.password_from_env"
                type="button"
                class="settings-button"
                @click="
                    clearPassword = !clearPassword;
                    password = '';
                "
            >
                {{ clearPassword ? 'Keep it' : 'Clear' }}
            </button>
        </SettingsText>
        <SettingsRow label="Test connection">
            <template #hint>
                <span v-if="testError" class="text-lava">{{ testError }}</span>
                <span v-else-if="result && !result.ok" class="text-lava">{{ result.error }}</span>
                <span v-else-if="result?.ok" class="text-emerald">
                    qBittorrent {{ result.version }} (WebAPI {{ result.webapi_version }})<template
                        v-if="result.default_save_path"
                        >, default save path {{ result.default_save_path }}</template
                    ><template v-if="result.categories?.length"
                        >, {{ result.categories.length }} categories</template
                    >
                </span>
                <template v-else>With the values above, saved or not.</template>
            </template>
            <button
                type="button"
                class="settings-button"
                :disabled="testing || !form.base_url"
                @click="test"
            >
                {{ testing ? 'Testing...' : 'Test' }}
            </button>
        </SettingsRow>
    </SettingsSection>
</template>
