<script setup lang="ts">
// One tracker: its status, the notes of the driver, the account form and, once saved, the
// crawl status and controls.
import type { TrackerAccountView, TrackerProxyView } from '~/types/trackerIndex';

const props = defineProps<{ account: TrackerAccountView; proxies: TrackerProxyView[] }>();
const emit = defineEmits<{ saved: [view: TrackerAccountView]; changed: [] }>();

const notes = computed(() => props.account.info.notes ?? []);
</script>

<template>
    <SettingsSection :title="account.info.name" plain>
        <template #description>
            <a
                :href="account.info.base_url"
                target="_blank"
                rel="noopener noreferrer"
                class="hover:text-white"
                >{{ account.info.base_url }}</a
            >
            <template v-if="account.account_name">
                · signed in as <span class="text-white/80">{{ account.account_name }}</span>
            </template>
            <template v-if="account.last_check_at">
                · checked <NuxtTime :datetime="account.last_check_at" relative />
            </template>
        </template>
        <template #actions><SettingsTorrentsTrackersStatusPill :account="account" /></template>
        <div class="space-y-3">
            <SettingsNotice
                v-if="account.status !== 'ok' && account.last_error"
                tone="error"
                :message="account.last_error"
            />
            <SettingsNotice v-if="notes.length">
                <ul class="list-disc space-y-1 pl-4">
                    <li v-for="(n, i) in notes" :key="i">{{ n }}</li>
                </ul>
            </SettingsNotice>
            <div class="settings-panel divide-border divide-y">
                <SettingsTorrentsTrackersAccountForm
                    :account="account"
                    :proxies="proxies"
                    @saved="emit('saved', $event)"
                    @tested="emit('changed')"
                />
                <SettingsTorrentsTrackersCrawlStatus
                    v-if="account.configured"
                    :account="account"
                    @changed="emit('changed')"
                />
            </div>
        </div>
    </SettingsSection>
</template>
