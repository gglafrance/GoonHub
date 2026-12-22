<script setup lang="ts">
import type { Audience, FriendRequestPolicy, PrivacySettings, PrivacyUpdate } from '~/types/social';

// Who sees each item (catalog from the server, grouped), who may send friend requests and
// messages.
const api = useApiSocial();

const settings = ref<PrivacySettings | null>(null);
const audiences = ref<Record<string, Audience>>({});
const policy = ref<FriendRequestPolicy>('everyone');
const loadError = ref('');

const items = computed(() => settings.value?.items ?? []);
const groups = computed(() => groupPrivacyItems(items.value));
const policyOptions = computed(() =>
    (settings.value?.friend_request_policies ?? []).map((p) => ({
        value: p.value,
        label: p.label,
    })),
);
const policyDescription = computed(
    () =>
        settings.value?.friend_request_policies.find((p) => p.value === policy.value)
            ?.description ?? '',
);
const hasCustom = computed(() => items.value.some((i) => audiences.value[i.key] !== i.default));

function adopt(value: PrivacySettings) {
    settings.value = value;
    audiences.value = Object.fromEntries(value.items.map((i) => [i.key, i.audience]));
    policy.value = value.friend_request_policy;
}
onMounted(async () => {
    try {
        adopt(await api.getPrivacySettings());
    } catch (e: unknown) {
        loadError.value =
            e instanceof Error ? e.message : 'The privacy settings could not be loaded';
    }
});

const changed = computed(() => items.value.filter((i) => audiences.value[i.key] !== i.audience));
useSettingsForm({
    dirty: () => changed.value.length > 0 || policy.value !== settings.value?.friend_request_policy,
    save: async () => {
        const update: PrivacyUpdate = {};
        // 'default' keeps following the default of the server
        if (changed.value.length) {
            update.items = Object.fromEntries(
                changed.value.map((i) => {
                    const audience = audiences.value[i.key]!;
                    return [i.key, audience === i.default ? 'default' : audience];
                }),
            );
        }
        if (policy.value !== settings.value?.friend_request_policy) {
            update.friend_request_policy = policy.value;
        }
        adopt(await api.updatePrivacySettings(update));
    },
    discard: () => settings.value && adopt(settings.value),
});

function resetAll() {
    audiences.value = Object.fromEntries(items.value.map((i) => [i.key, i.default]));
}
</script>

<template>
    <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
    <SettingsLoading v-else-if="!settings" :rows="8" />
    <div v-else class="space-y-9">
        <div class="space-y-3">
            <SettingsNotice>
                Friends see everything except “Only me”. Anyone can follow you, so “Followers” is
                close to everyone: pick Mutuals or Friends to restrict. This applies to
                administrators too.
            </SettingsNotice>
            <button v-if="hasCustom" type="button" class="settings-button" @click="resetAll">
                <Icon name="heroicons:arrow-uturn-left" size="15" />
                Reset to defaults
            </button>
        </div>

        <SettingsSection v-for="g in groups" :key="g.group" :title="g.group">
            <SettingsPrivacyInvisibleToggle v-if="g.group === 'Presence'" />
            <SettingsPrivacyAudienceRow
                v-for="item in g.items"
                :key="item.key"
                v-model="audiences[item.key]!"
                :item="item"
                :audiences="settings.audiences"
            />
        </SettingsSection>

        <SettingsSection title="Friend requests and messages">
            <SettingsSelect
                v-model="policy"
                label="Who can send friend requests"
                :hint="policyDescription"
                :options="policyOptions"
            />
            <SettingsPrivacyMessages />
        </SettingsSection>
    </div>
</template>
