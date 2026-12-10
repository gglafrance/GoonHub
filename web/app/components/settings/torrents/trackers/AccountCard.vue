<script setup lang="ts">
// One tracker: its status, the notes of the driver, the account form and, once saved, the
// crawl status and controls.
import type { TrackerAccountView, TrackerProxyView } from '~/types/trackerIndex';

const props = defineProps<{ account: TrackerAccountView; proxies: TrackerProxyView[] }>();
const emit = defineEmits<{ saved: [view: TrackerAccountView]; changed: [] }>();

const notes = computed(() => props.account.info.notes ?? []);
</script>

<template>
    <div class="glass-panel space-y-4 p-5">
        <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0">
                <h3 class="flex items-center gap-2 text-sm font-semibold text-white">
                    {{ account.info.name }}
                    <SettingsTorrentsTrackersStatusPill :account="account" />
                </h3>
                <p class="text-dim mt-0.5 text-[11px]">
                    <a
                        :href="account.info.base_url"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="hover:text-white"
                    >
                        {{ account.info.base_url }}
                    </a>
                    <template v-if="account.account_name">
                        · signed in as
                        <span class="text-white/80">{{ account.account_name }}</span>
                    </template>
                    <template v-if="account.last_check_at">
                        · checked <NuxtTime :datetime="account.last_check_at" relative />
                    </template>
                </p>
                <p
                    v-if="account.status !== 'ok' && account.last_error"
                    class="text-lava mt-1 text-[11px]"
                >
                    {{ account.last_error }}
                </p>
            </div>
        </div>
        <ul
            v-if="notes.length"
            class="text-dim list-disc space-y-0.5 pl-4 text-[11px] leading-snug"
        >
            <li v-for="(n, i) in notes" :key="i">{{ n }}</li>
        </ul>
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
</template>
