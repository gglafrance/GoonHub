<script setup lang="ts">
// How to get the cookies of a signed-in browser (docs/TRACKER_INDEX.md, "Getting the cookies of
// gaytor.rent").
defineProps<{ name: string }>();
const open = ref(false);
</script>

<template>
    <div class="text-dim text-[11px] leading-relaxed">
        <button
            type="button"
            class="flex items-center gap-1 hover:text-white"
            :aria-expanded="open"
            @click="open = !open"
        >
            <Icon name="heroicons:question-mark-circle" size="13" />
            How to get the cookies
        </button>
        <ol v-if="open" class="mt-1.5 list-decimal space-y-0.5 pl-5">
            <li>Sign in on {{ name }} in a browser with "Keep me signed in: 1 year".</li>
            <li>Open the developer tools (F12), tab Network, and reload a page of the site.</li>
            <li>
                Select the request of the page and copy the value of its
                <code class="text-white/80">Cookie</code> request header, and of its
                <code class="text-white/80">User-Agent</code> header.
            </li>
            <li>Paste both here, then Test and Save.</li>
            <li>
                Keep using the same browser User-Agent. Signing out in that browser ends the
                session: paste new cookies then.
            </li>
        </ol>
    </div>
</template>
