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

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <form
                class="border-border bg-panel mx-4 w-full max-w-md space-y-3 rounded-xl border p-5
                    shadow-2xl"
                @submit.prevent="save"
            >
                <h3 class="text-sm font-semibold text-white">
                    {{ proxy ? `Edit ${proxy.name}` : 'Add a proxy' }}
                </h3>
                <label class="text-dim block text-[11px]">
                    Name
                    <input v-model="form.name" required maxlength="100" :class="input" />
                </label>
                <label class="text-dim block text-[11px]">
                    Type
                    <select v-model="form.scheme" :class="input">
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
                    <label class="text-dim text-[11px]">
                        Host
                        <input v-model="form.host" required spellcheck="false" :class="input" />
                    </label>
                    <label class="text-dim text-[11px]">
                        Port
                        <input
                            v-model.number="form.port"
                            type="number"
                            min="1"
                            max="65535"
                            :class="input"
                        />
                    </label>
                </div>
                <label class="text-dim block text-[11px]">
                    User name (optional)
                    <input v-model="form.username" autocomplete="off" :class="input" />
                </label>
                <SettingsTorrentsTrackersSecretField
                    v-model="password"
                    label="Password (optional)"
                    :saved="!!proxy?.has_password"
                />
                <SettingsTorrentsTrackersProxyTestResult v-if="result" :result="result" />
                <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
                <div class="flex justify-end gap-2 pt-1">
                    <button
                        type="button"
                        class="border-border text-muted rounded-lg border px-3 py-1.5 text-xs
                            hover:text-white disabled:opacity-40"
                        :disabled="testing || !form.host"
                        @click="test"
                    >
                        {{ testing ? 'Testing...' : 'Test' }}
                    </button>
                    <button
                        type="button"
                        class="border-border rounded-lg border px-3 py-1.5 text-xs text-white
                            hover:bg-white/5"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        type="submit"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs
                            font-semibold text-white disabled:opacity-40"
                        :disabled="saving"
                    >
                        {{ saving ? 'Saving...' : 'Save' }}
                    </button>
                </div>
            </form>
        </div>
    </Teleport>
</template>
