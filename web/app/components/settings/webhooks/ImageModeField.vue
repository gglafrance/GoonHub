<script setup lang="ts">
// Image mode of a webhook: scene covers (and actor pictures, studio logos of the audit
// entries) attached to the messages, so Discord shows them even when GoonHub is private.
import type { WebhookImageMode } from '~/types/webhooks';

defineProps<{ imagesEnabled: boolean }>();
const mode = defineModel<WebhookImageMode>({ required: true });
</script>

<template>
    <div>
        <span class="text-dim mb-1 block text-[10px] font-medium tracking-wider uppercase">
            Images
        </span>
        <div class="grid grid-cols-3 gap-1.5" role="radiogroup" aria-label="Images">
            <button
                v-for="m in WEBHOOK_IMAGE_MODES"
                :key="m.value"
                type="button"
                role="radio"
                :aria-checked="mode === m.value"
                :title="m.hint"
                class="rounded-lg border px-2 py-1.5 text-left transition-colors"
                :class="
                    mode === m.value
                        ? 'border-lava/40 bg-lava/10 text-white'
                        : 'border-border text-dim hover:bg-white/5 hover:text-white'
                "
                @click="mode = m.value"
            >
                <span class="block text-[11px] font-medium">{{ m.label }}</span>
                <span class="block text-[10px] leading-tight opacity-70">{{ m.hint }}</span>
            </button>
        </div>
        <p class="text-dim mt-1 text-[10px]">
            Scene covers, actor pictures and studio logos are uploaded with the message: Discord
            shows them even if GoonHub is not reachable from the internet.
        </p>
        <p v-if="!imagesEnabled && mode !== 'off'" class="mt-1 text-[10px] text-amber-400">
            Images are turned off on this server (webhooks.include_images): none will be sent.
        </p>
    </div>
</template>
