<script setup lang="ts">
// Timezone field shared by the stats widget config forms. An empty value is filled with the
// browser timezone so that hours and days match the user's clock.
const tz = defineModel<string>({ default: '' });

const browserTz = (() => {
    try {
        return Intl.DateTimeFormat().resolvedOptions().timeZone || '';
    } catch {
        return '';
    }
})();

onMounted(() => {
    if (!tz.value && browserTz) tz.value = browserTz;
});
</script>

<template>
    <div>
        <label class="mb-1.5 block text-[13px] font-medium text-white"> Timezone </label>
        <div class="flex gap-2">
            <input
                v-model.trim="tz"
                type="text"
                maxlength="64"
                placeholder="Europe/Paris"
                class="settings-input flex-1 font-mono"
            />
            <button
                v-if="browserTz && tz !== browserTz"
                class="border-border text-dim rounded-lg border px-2.5 text-xs transition-colors
                    hover:text-white"
                @click="tz = browserTz"
            >
                Use browser ({{ browserTz }})
            </button>
        </div>
        <p class="text-dim mt-1 text-xs">
            IANA name used for hours and days (empty: server timezone).
        </p>
    </div>
</template>
