<script setup lang="ts">
// Add or edit a proxy (the password is write-only: empty keeps the saved one), with a test of
// the typed settings.
import type {
    TrackerProxyInput,
    TrackerProxyScheme,
    TrackerProxyTestResult,
    TrackerProxyView,
} from '~/types/trackerIndex';

const props = defineProps<{ visible: boolean; proxy: TrackerProxyView | null }>();
const emit = defineEmits<{ close: []; saved: [] }>();

const api = useApiTrackerIndex();
const SCHEMES: { value: TrackerProxyScheme; label: string }[] = [
    { value: 'socks5h', label: 'socks5h (recommended: the proxy resolves the names)' },
    { value: 'socks5', label: 'socks5' },
    { value: 'http', label: 'http' },
    { value: 'https', label: 'https' },
];

const form = reactive({
    name: '',
    scheme: 'socks5h' as TrackerProxyScheme,
    host: '',
    port: 1080,
    username: '',
});
const password = ref<string | undefined>(undefined);
const saving = ref(false);
const testing = ref(false);
const error = ref('');
const result = ref<TrackerProxyTestResult | null>(null);

watch(
    () => props.visible,
    (v) => {
        if (!v) return;
        const p = props.proxy;
        Object.assign(form, {
            name: p?.name ?? '',
            scheme: p?.scheme ?? 'socks5h',
            host: p?.host ?? '',
            port: p?.port ?? 1080,
            username: p?.username ?? '',
        });
        password.value = undefined;
        error.value = '';
        result.value = null;
    },
);

function body(): TrackerProxyInput {
    const out: TrackerProxyInput = {
        name: form.name.trim(),
        scheme: form.scheme,
        host: form.host.trim(),
        port: Number(form.port) || 0,
        username: form.username.trim(),
    };
    if (password.value !== undefined) out.password = password.value;
    return out;
}

async function test() {
    testing.value = true;
    error.value = '';
    result.value = null;
    try {
        result.value = await api.testProxy({ ...body(), id: props.proxy?.id });
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The test failed';
    } finally {
        testing.value = false;
    }
}

async function save() {
    saving.value = true;
    error.value = '';
    try {
        if (props.proxy) await api.updateProxy(props.proxy.id, body());
        else await api.createProxy(body());
        emit('saved');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the proxy';
    } finally {
        saving.value = false;
    }
}

const onKey = (e: KeyboardEvent) => {
    if (props.visible && e.key === 'Escape') emit('close');
};
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <form
                class="settings-page border-border bg-panel mx-4 w-full max-w-md space-y-3
                    rounded-xl border p-5 shadow-2xl"
                @submit.prevent="save"
            >
                <h3 class="text-[15px] font-semibold text-white">
                    {{ proxy ? `Edit ${proxy.name}` : 'Add a proxy' }}
                </h3>
                <label class="block text-sm font-medium text-white">
                    Name
                    <input
                        v-model="form.name"
                        required
                        maxlength="100"
                        class="settings-input mt-1.5 w-full"
                    />
                </label>
                <label class="block text-sm font-medium text-white">
                    Type
                    <select v-model="form.scheme" class="settings-select mt-1.5 w-full">
                        <option
                            v-for="s in SCHEMES"
                            :key="s.value"
                            :value="s.value"
                            class="bg-panel"
                        >
                            {{ s.label }}
                        </option>
                    </select>
                </label>
                <div class="grid grid-cols-[1fr_6rem] gap-2">
                    <label class="text-sm font-medium text-white">
                        Host
                        <input
                            v-model="form.host"
                            required
                            spellcheck="false"
                            class="settings-input mt-1.5 w-full"
                        />
                    </label>
                    <label class="text-sm font-medium text-white">
                        Port
                        <input
                            v-model.number="form.port"
                            type="number"
                            min="1"
                            max="65535"
                            class="settings-input mt-1.5 w-full"
                        />
                    </label>
                </div>
                <label class="block text-sm font-medium text-white">
                    User name (optional)
                    <input
                        v-model="form.username"
                        autocomplete="off"
                        class="settings-input mt-1.5 w-full"
                    />
                </label>
                <SettingsTorrentsTrackersSecretField
                    v-model="password"
                    label="Password (optional)"
                    :saved="!!proxy?.has_password"
                />
                <SettingsTorrentsTrackersProxyTestResult v-if="result" :result="result" />
                <p v-if="error" class="text-lava text-[13px]">{{ error }}</p>
                <div class="flex justify-end gap-2 pt-1">
                    <button
                        type="button"
                        class="settings-button"
                        :disabled="testing || !form.host"
                        @click="test"
                    >
                        {{ testing ? 'Testing...' : 'Test' }}
                    </button>
                    <button type="button" class="settings-button" @click="emit('close')">
                        Cancel
                    </button>
                    <button type="submit" class="settings-button-primary" :disabled="saving">
                        {{ saving ? 'Saving...' : 'Save' }}
                    </button>
                </div>
            </form>
        </div>
    </Teleport>
</template>
