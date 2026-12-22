<script setup lang="ts">
// Status of a tracker account: not set up, disabled, ok, signed out, error.
import type { TrackerAccountView } from '~/types/trackerIndex';

const props = defineProps<{ account: TrackerAccountView }>();

const pill = computed(() => {
    const a = props.account;
    if (!a.configured) return { label: 'Not set up', cls: 'border-border text-dim' };
    if (!a.enabled) return { label: 'Disabled', cls: 'border-border text-dim' };
    switch (a.status) {
        case 'ok':
            return { label: 'Signed in', cls: 'border-emerald/40 text-emerald bg-emerald/5' };
        case 'signed_out':
            return { label: 'Signed out', cls: 'border-lava/40 text-lava bg-lava/5' };
        case 'error':
            return { label: 'Error', cls: 'border-amber-500/40 text-amber-400 bg-amber-500/5' };
    }
    return { label: 'Not checked', cls: 'border-border text-dim' };
});
</script>

<template>
    <span class="rounded-full border px-2.5 py-0.5 text-[13px] font-medium" :class="pill.cls">
        {{ pill.label }}
    </span>
</template>
