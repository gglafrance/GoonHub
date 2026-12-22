<script setup lang="ts">
import type { TracklistSettings, TracklistStatus } from '~/types/tracklist';

// Settings > Tracklists: the analysis with analysis:manage, the hidden matches with tracklist:edit
const perms = useMyPermissions();
</script>

<template>
    <div class="space-y-9">
        <SettingsAnalysisPanel
            v-if="perms.has('analysis:manage')"
            kind="tracklists"
            title="Analysis"
            description="Compares the fingerprints already stored to find the parts videos have in common. No video file is read."
            :groups="TRACKLIST_FIELDS"
            :facts="
                (_: TracklistSettings, s: TracklistStatus) => [
                    `${s.segments.toLocaleString()} shared passages in ${s.scenes.toLocaleString()} videos`,
                ]
            "
        />
        <SettingsAnalysisHiddenSegments v-if="perms.has('tracklist:edit')" />
    </div>
</template>
