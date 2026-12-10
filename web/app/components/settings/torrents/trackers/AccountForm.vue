<script setup lang="ts">
// Settings of a tracker account: enabled, sign-in and connection (SignInFields), index settings
// (IndexFields); Test and Save. The form is filled from the account once and again after a
// save (the 5 s polling of the status does not overwrite what is being typed).
import type {
    TrackerAccountInput,
    TrackerAccountView,
    TrackerAuthKind,
    TrackerIndexForm,
    TrackerProxyView,
    TrackerSignInForm,
    TrackerTestResult,
} from '~/types/trackerIndex';

const props = defineProps<{ account: TrackerAccountView; proxies: TrackerProxyView[] }>();
const emit = defineEmits<{ saved: [view: TrackerAccountView]; tested: [] }>();

const api = useApiTrackerIndex();
const { message, error, clearMessages } = useSettingsMessage();

const enabled = ref(false);
const signIn = reactive<TrackerSignInForm>({
    auth_kind: 'cookie',
    username: undefined,
    password: undefined,
    cookies: undefined,
    user_agent: '',
    proxy_id: null,
});
const index = reactive<TrackerIndexForm>({
    index_enabled: true,
    interval_seconds: 3,
    refresh_minutes: 30,
    details_mode: 'new',
    resync_days: 14,
});
const testing = ref(false);
const saving = ref(false);
const testResult = ref<TrackerTestResult | null>(null);

function fill(a: TrackerAccountView) {
    enabled.value = a.configured ? a.enabled : true;
    Object.assign(signIn, {
        auth_kind: (a.auth_kind || a.info.auth[0] || 'cookie') as TrackerAuthKind,
        username: undefined,
        password: undefined,
        cookies: undefined,
        user_agent: a.user_agent,
        proxy_id: a.proxy_id,
    });
    Object.assign(index, {
        index_enabled: a.configured ? a.index_enabled : true,
        interval_seconds: trackerIntervalSeconds(a.request_interval_ms || 3000),
        refresh_minutes: a.refresh_minutes || 30,
        details_mode: a.details_mode || 'new',
        resync_days: a.resync_days ?? 14,
    });
}
fill(props.account);

function body(): TrackerAccountInput {
    const out: TrackerAccountInput = {
        enabled: enabled.value,
        auth_kind: signIn.auth_kind,
        user_agent: signIn.user_agent.trim(),
        proxy_id: signIn.proxy_id,
        index_enabled: index.index_enabled,
        request_interval_ms: trackerIntervalMs(Number(index.interval_seconds) || 1),
        refresh_minutes: Number(index.refresh_minutes) || 30,
        details_mode: index.details_mode,
        resync_days: Math.max(0, Number(index.resync_days) || 0),
    };
    if (signIn.username !== undefined) out.username = signIn.username.trim();
    if (signIn.password !== undefined) out.password = signIn.password;
    if (signIn.cookies !== undefined) out.cookies = signIn.cookies;
    return out;
}

async function test() {
    clearMessages();
    testing.value = true;
    testResult.value = null;
    try {
        testResult.value = await api.testAccount(props.account.tracker, body());
        emit('tested');
    } catch (e) {
        error.value = trackerApiErrorText(e, 'The test failed');
    } finally {
        testing.value = false;
    }
}

async function save() {
    clearMessages();
    saving.value = true;
    try {
        const view = await api.saveAccount(props.account.tracker, body());
        fill(view);
        message.value = 'Saved';
        emit('saved', view);
    } catch (e) {
        error.value = trackerApiErrorText(e, 'Failed to save');
    } finally {
        saving.value = false;
    }
}
</script>

<template>
    <div class="space-y-4">
        <div class="flex items-center justify-between gap-3">
            <div>
                <p class="text-xs text-white">Enabled</p>
                <p class="text-dim text-[11px]">Off: no crawl and no search on this tracker.</p>
            </div>
            <UiToggle v-model="enabled" />
        </div>
        <SettingsTorrentsTrackersSignInFields
            :form="signIn"
            :account="account"
            :proxies="proxies"
        />
        <SettingsTorrentsTrackersIndexFields :form="index" />
        <SettingsTorrentsTrackersTestResult v-if="testResult" :result="testResult" />

        <div class="flex flex-wrap items-center justify-end gap-3">
            <span v-if="message" class="text-emerald text-[11px]">{{ message }}</span>
            <span v-if="error" class="text-lava text-[11px]">{{ error }}</span>
            <button
                type="button"
                class="border-border text-muted rounded-lg border px-4 py-1.5 text-xs
                    hover:text-white disabled:opacity-40"
                :disabled="testing"
                @click="test"
            >
                {{ testing ? 'Testing...' : 'Test' }}
            </button>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs font-semibold
                    text-white disabled:opacity-40"
                :disabled="saving"
                @click="save"
            >
                {{ saving ? 'Saving...' : 'Save' }}
            </button>
        </div>
    </div>
</template>
