<script setup lang="ts">
// Outcome of a proxy test: the exit address and the latency, or the error.
import type { TrackerProxyTestResult } from '~/types/trackerIndex';

defineProps<{ result: TrackerProxyTestResult }>();
</script>

<template>
    <p class="text-[11px]" :class="result.ok ? 'text-emerald' : 'text-lava'">
        <template v-if="result.ok">
            Works<template v-if="result.exit_ip">
                · exit address <code class="text-white/80">{{ result.exit_ip }}</code></template
            >
            · {{ result.latency_ms }} ms
        </template>
        <template v-else>{{ result.error || 'The proxy test failed.' }}</template>
    </p>
</template>
