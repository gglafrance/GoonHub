<script setup lang="ts">
// Stream-aware throttling: qBittorrent's alternative speed limits (written to its preferences
// on save) while GoonHub serves videos, and back after the idle delay. GoonHub only undoes
// its own change, and does nothing while qBittorrent's own scheduler is on.
import type { TorrentOpsConfig, TorrentThrottleStatus } from '~/types/torrentOps';

defineProps<{ status: TorrentThrottleStatus | null; warning?: string }>();
const form = defineModel<TorrentOpsConfig>({ required: true });
</script>

<template>
    <SettingsSection
        title="Throttling while videos play"
        description="qBittorrent switches to its alternative speed limits while GoonHub streams a video. Limits you turn on or off by hand stay as you left them until the streams stop."
    >
        <div v-if="status?.scheduler_enabled || warning" class="space-y-2 px-4 py-3.5 sm:px-5">
            <SettingsNotice
                v-if="status?.scheduler_enabled"
                tone="warning"
                message="The speed scheduler of qBittorrent is on and controls the alternative limits: GoonHub does nothing while it is enabled."
            />
            <SettingsNotice v-if="warning" tone="warning" :message="warning" />
        </div>
        <SettingsSwitch
            v-model="form.throttle_enabled"
            label="Use the alternative speed limits while videos play"
        >
            <template v-if="status" #hint>
                Now {{ status.alt_on ? 'on' : 'off' }}
                <template v-if="status.engaged">(turned on by GoonHub)</template>
                <template v-else-if="status.suppressed">
                    (turned off by hand while streaming)
                </template>
                · {{ status.active_streams }} stream{{ status.active_streams === 1 ? '' : 's' }}
                <template v-if="status.error"> · {{ status.error }}</template>
            </template>
        </SettingsSwitch>
        <SettingsNumber
            v-model="form.throttle_alt_dl_kib"
            label="Download limit"
            hint="0 for unlimited. Written to qBittorrent when you save."
            unit="KiB/s"
            :min="0"
            :max="10485760"
        />
        <SettingsNumber
            v-model="form.throttle_alt_up_kib"
            label="Upload limit"
            hint="0 for unlimited. Written to qBittorrent when you save."
            unit="KiB/s"
            :min="0"
            :max="10485760"
        />
        <SettingsNumber
            v-model="form.throttle_idle_seconds"
            label="Back to normal after"
            hint="Without any stream."
            unit="s"
            :min="10"
        />
    </SettingsSection>
</template>
