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

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <div class="space-y-3">
        <div class="grid gap-3 md:grid-cols-2">
            <label class="text-dim text-[11px]">
                Sign in with
                <select
                    v-model="props.form.auth_kind"
                    :class="input"
                    :disabled="account.info.auth.length < 2"
                >
                    <option v-for="k in account.info.auth" :key="k" :value="k" class="bg-panel">
                        {{ AUTH_LABELS[k] ?? k }}
                    </option>
                </select>
            </label>
            <label class="text-dim text-[11px]">
                Connection
                <select v-model="props.form.proxy_id" :class="input">
                    <option :value="null" class="bg-panel">Direct</option>
                    <option v-for="p in proxies" :key="p.id" :value="p.id" class="bg-panel">
                        {{ p.name }} ({{ p.scheme }}://{{ p.host }}:{{ p.port }})
                    </option>
                </select>
            </label>
            <SettingsTorrentsTrackersSecretField
                v-if="usesCredentials"
                v-model="props.form.username"
                label="User name"
                :saved="account.has_username"
                plain
            />
            <SettingsTorrentsTrackersSecretField
                v-if="usesCredentials"
                v-model="props.form.password"
                label="Password"
                :saved="account.has_password"
            />
        </div>

        <template v-if="usesCookies">
            <SettingsTorrentsTrackersSecretField
                v-model="props.form.cookies"
                label="Cookies (the Cookie request header of a signed-in browser)"
                :saved="account.has_cookies"
                multiline
            />
            <SettingsTorrentsTrackersCookieHelp :name="account.info.name" />
        </template>

        <div class="text-dim space-y-1 text-[11px]">
            <div class="flex items-center justify-between gap-2">
                <span>User-Agent{{ usesCookies ? ' (the same browser as the cookies)' : '' }}</span>
                <button type="button" class="hover:text-white" @click="fillBrowserUserAgent">
                    Use this browser's User-Agent
                </button>
            </div>
            <input
                v-model="props.form.user_agent"
                spellcheck="false"
                :class="[input, 'font-mono']"
            />
        </div>
    </div>
</template>
