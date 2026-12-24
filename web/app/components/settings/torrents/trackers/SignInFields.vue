<script setup lang="ts">
// Sign-in of a tracker account: the methods of the driver, user name and password or cookies
// (write-only), the User-Agent and the connection (direct or a proxy).
import type {
    TrackerAccountView,
    TrackerAuthKind,
    TrackerProxyView,
    TrackerSignInForm,
} from '~/types/trackerIndex';

const props = defineProps<{
    form: TrackerSignInForm;
    account: TrackerAccountView;
    proxies: TrackerProxyView[];
}>();

const AUTH_LABELS: Record<TrackerAuthKind, string> = {
    cookie: 'Browser cookies',
    credentials: 'User name and password',
};

const usesCookies = computed(() => props.form.auth_kind === 'cookie');
const usesCredentials = computed(() => props.form.auth_kind === 'credentials');

function fillBrowserUserAgent() {
    props.form.user_agent = navigator.userAgent;
}
</script>

<template>
    <div class="divide-border divide-y">
        <SettingsRow label="Sign in with" :for="`${account.tracker}-auth`">
            <select
                :id="`${account.tracker}-auth`"
                v-model="props.form.auth_kind"
                class="settings-select w-64 max-w-full"
                :disabled="account.info.auth.length < 2"
            >
                <option v-for="k in account.info.auth" :key="k" :value="k">
                    {{ AUTH_LABELS[k] ?? k }}
                </option>
            </select>
        </SettingsRow>
        <div v-if="usesCredentials" class="grid gap-4 px-4 py-3.5 sm:grid-cols-2 sm:px-5">
            <SettingsTorrentsTrackersSecretField
                v-model="props.form.username"
                label="User name"
                :saved="account.has_username"
                plain
            />
            <SettingsTorrentsTrackersSecretField
                v-model="props.form.password"
                label="Password"
                :saved="account.has_password"
            />
        </div>
        <div v-if="usesCookies" class="space-y-2 px-4 py-3.5 sm:px-5">
            <SettingsTorrentsTrackersSecretField
                v-model="props.form.cookies"
                label="Cookies"
                hint="The Cookie request header of a signed-in browser."
                :saved="account.has_cookies"
                multiline
            />
            <SettingsTorrentsTrackersCookieHelp :name="account.info.name" />
        </div>
        <SettingsRow
            label="Connection"
            hint="Through a proxy, never directly when the proxy fails."
            :for="`${account.tracker}-proxy`"
        >
            <select
                :id="`${account.tracker}-proxy`"
                v-model="props.form.proxy_id"
                class="settings-select w-64 max-w-full"
            >
                <option :value="null">Direct</option>
                <option v-for="p in proxies" :key="p.id" :value="p.id">
                    {{ p.name }} ({{ p.scheme }}://{{ p.host }}:{{ p.port }})
                </option>
            </select>
        </SettingsRow>
        <SettingsRow
            label="User-Agent"
            :hint="usesCookies ? 'Of the browser the cookies come from.' : ''"
            :for="`${account.tracker}-ua`"
            stack
        >
            <div class="flex flex-wrap gap-2">
                <input
                    :id="`${account.tracker}-ua`"
                    v-model="props.form.user_agent"
                    spellcheck="false"
                    class="settings-input min-w-0 flex-1 basis-60 font-mono"
                />
                <button type="button" class="settings-button" @click="fillBrowserUserAgent">
                    Use this browser's
                </button>
            </div>
        </SettingsRow>
    </div>
</template>
