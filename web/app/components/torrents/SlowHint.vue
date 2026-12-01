<script setup lang="ts">
// Discreet hint shown on the torrent pages while qBittorrent answers slowly (status.busy, kept
// live by the torrent:status event): the pages then show the data of the last sync.
const store = useTorrentsStore();
const busy = computed(() => store.status?.busy === true);
const latency = computed(() => {
    const ms = store.status?.client_latency_ms ?? 0;
    return ms >= 1000 ? `${(ms / 1000).toFixed(1)} s` : `${ms} ms`;
});
</script>

<template>
    <p
        v-if="busy"
        class="text-dim mb-3 flex items-center gap-1.5 text-[11px]"
        role="status"
        :title="`Average answer time: ${latency}`"
    >
        <Icon name="heroicons:clock" size="12" class="text-amber-400" />
        qBittorrent is slow to answer, data may be a few seconds old.
    </p>
</template>
