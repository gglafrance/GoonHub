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
        <div v-if="open" class="mt-1.5 space-y-1.5">
            <p class="text-lava/90">
                The session of {{ name }} is tied to the browser and to the connection: cookies used
                from another address or another User-Agent are refused and the tracker signs that
                session out everywhere. Never paste the cookies of your everyday browser.
            </p>
            <ol class="list-decimal space-y-0.5 pl-5">
                <li>
                    Open a browser profile used only for GoonHub, going through the same connection
                    as this account (its proxy, or direct). See docs/TRACKER_INDEX.md, "Getting the
                    cookies of gaytor.rent", for the SSH tunnel to the VPN proxy.
                </li>
                <li>Sign in on {{ name }} there, with "Keep me signed in: 1 year".</li>
                <li>Open the developer tools (F12), tab Network, and reload a page of the site.</li>
                <li>
                    Select the request of the page and copy the value of its
                    <code class="text-white/80">Cookie</code> request header and of its
                    <code class="text-white/80">User-Agent</code> header.
                </li>
                <li>
                    Paste both here, then Test and Save. Then close that profile without signing
                    out.
                </li>
            </ol>
        </div>
    </div>
</template>
