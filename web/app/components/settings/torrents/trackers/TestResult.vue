<script setup lang="ts">
// Outcome of "Test": the account name and figures, the torrents of the tracker, the latency,
// or the error.
import type { TrackerTestResult } from '~/types/trackerIndex';

const props = defineProps<{ result: TrackerTestResult }>();

const facts = computed(() => Object.entries(props.result.account?.facts ?? {}));
</script>

<template>
    <div
        class="rounded-lg border px-3 py-2 text-[11px]"
        :class="result.ok ? 'border-emerald/30 bg-emerald/5' : 'border-lava/20 bg-lava/5 text-lava'"
    >
        <template v-if="result.ok">
            <p class="text-emerald">
                Signed in<template v-if="result.account?.username">
                    as <span class="font-medium">{{ result.account.username }}</span></template
                >. {{ result.total.toLocaleString('en-US') }} torrents on the tracker ·
                {{ result.latency_ms }} ms
            </p>
            <p v-if="facts.length" class="text-dim mt-0.5">
                <span v-for="[k, v] in facts" :key="k" class="mr-3">
                    {{ k }}: <span class="text-white/80">{{ v }}</span>
                </span>
            </p>
        </template>
        <p v-else>{{ result.error || trackerErrorText(result.code) }}</p>
    </div>
</template>
