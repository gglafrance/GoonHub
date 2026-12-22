<script setup lang="ts">
// Image mode of a webhook: scene covers (and actor pictures, studio logos of the audit
// entries) attached to the messages, so Discord shows them even when GoonHub is private.
import type { WebhookImageMode } from '~/types/webhooks';

defineProps<{ imagesEnabled: boolean }>();
const mode = defineModel<WebhookImageMode>({ required: true });
</script>

<template>
    <div>
        <span class="mb-1.5 block text-[13px] font-medium text-white"> Images </span>
        <div class="grid gap-2 sm:grid-cols-3" role="radiogroup" aria-label="Images">
            <button
                v-for="m in WEBHOOK_IMAGE_MODES"
                :key="m.value"
                type="button"
                role="radio"
                :aria-checked="mode === m.value"
                :title="m.hint"
                class="rounded-lg border px-3 py-2 text-left transition-colors"
                :class="
                    mode === m.value
                        ? 'border-lava/40 bg-lava/10 text-white'
                        : 'border-border text-dim hover:bg-white/5 hover:text-white'
                "
                @click="mode = m.value"
            >
                <span class="block text-[13px] font-medium">{{ m.label }}</span>
                <span class="block text-xs leading-tight opacity-70">{{ m.hint }}</span>
            </button>
        </div>
        <p class="text-dim mt-1 text-xs">
            Scene covers, actor pictures and studio logos are uploaded with the message: Discord
            shows them even if GoonHub is not reachable from the internet.
        </p>
        <p v-if="!imagesEnabled && mode !== 'off'" class="mt-1 text-xs text-amber-400">
            Images are turned off on this server (webhooks.include_images): none will be sent.
        </p>
    </div>
</template>
