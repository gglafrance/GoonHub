<script setup lang="ts">
// Dialogs of "Add" (useTrackerIndexAdd): the quota confirmation and the Add dialog. Placed after
// the details drawer so that they open above it.
const flow = useTrackerIndexAdd();
const { confirming, items, open } = flow;
</script>

<template>
    <UiConfirmModal
        :visible="!!confirming"
        title="Download the .torrent?"
        confirm-label="Download and add"
        icon="heroicons:arrow-down-tray"
        @close="confirming = null"
        @confirm="confirming && flow.download(confirming)"
    >
        <p>
            {{ confirming?.tracker_name || confirming?.tracker }} counts every .torrent download
            against the daily quota of your account (tied to your ratio).
        </p>
        <p>The Add dialog opens once it is downloaded: nothing is added before you confirm it.</p>
    </UiConfirmModal>
    <TorrentsAddModal
        :visible="open"
        :initial-items="items"
        @close="open = false"
        @added="flow.added"
    />
</template>
