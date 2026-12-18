<script setup lang="ts">
// WebUI URL, credentials (the password is write-only) and the connection test.
import type {
    TorrentCategory,
    TorrentConnectionTest,
    TorrentSettingsUpdate,
    TorrentSettingsView,
} from '~/types/torrents';

defineProps<{ view: TorrentSettingsView | null }>();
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

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <div class="space-y-3">
        <div class="grid gap-3 md:grid-cols-3">
            <label class="text-dim text-[11px]">
                WebUI URL
                <input
                    v-model="form.base_url"
                    placeholder="http://qbittorrent:8080"
                    :class="input"
                    autocomplete="off"
                />
            </label>
            <label class="text-dim text-[11px]">
                Username
                <input v-model="form.username" :class="input" autocomplete="off" />
            </label>
            <label class="text-dim text-[11px]">
                Password
                <input
                    v-model="password"
                    type="password"
                    autocomplete="new-password"
                    :placeholder="
                        view?.password_from_env
                            ? 'Set by GOONHUB_QBITTORRENT_PASSWORD'
                            : view?.has_password && !clearPassword
                              ? 'Stored (type to replace)'
                              : 'Not set'
                    "
                    :disabled="view?.password_from_env"
                    :class="input"
                />
                <button
                    v-if="view?.has_password && !view.password_from_env"
                    type="button"
                    class="text-dim hover:text-lava mt-1 text-[10px]"
                    @click="
                        clearPassword = !clearPassword;
                        password = '';
                    "
                >
                    {{ clearPassword ? 'Keep the stored password' : 'Clear the stored password' }}
                </button>
            </label>
        </div>
        <div class="flex flex-wrap items-center gap-2">
            <button
                type="button"
                class="border-border text-muted hover:border-lava/30 rounded-md border px-3 py-1
                    text-[11px] hover:text-white disabled:opacity-40"
                :disabled="testing || !form.base_url"
                @click="test"
            >
                {{ testing ? 'Testing...' : 'Test connection' }}
            </button>
            <span v-if="testError" class="text-lava text-[11px]">{{ testError }}</span>
            <span v-else-if="result && !result.ok" class="text-lava text-[11px]">
                {{ result.error }}
            </span>
            <span v-else-if="result?.ok" class="text-emerald text-[11px]">
                qBittorrent {{ result.version }} (WebAPI {{ result.webapi_version }})<template
                    v-if="result.default_save_path"
                >
                    , default save path {{ result.default_save_path }}</template
                ><template v-if="result.categories?.length">
                    , {{ result.categories.length }} categories</template
                >
            </span>
        </div>
    </div>
</template>
