<script setup lang="ts">
import type { WhatsNewRelease } from '~/types/whatsNew';

// A release: its title and date, then its entries.
defineProps<{
    release: WhatsNewRelease;
    showUnread?: boolean;
}>();
const emit = defineEmits<{ navigate: [] }>();
</script>

<template>
    <section>
        <header class="mb-2 flex items-baseline justify-between gap-3">
            <h3 class="text-xs font-semibold tracking-wide text-white">{{ release.title }}</h3>
            <UiFormattedDate
                :datetime="release.date"
                utc
                class="text-dim shrink-0 font-mono text-[10px]"
            />
        </header>
        <div class="space-y-2">
            <WhatsNewEntry
                v-for="entry in release.entries"
                :key="entry.id"
                :entry="entry"
                :show-unread="showUnread"
                @navigate="emit('navigate')"
            />
        </div>
    </section>
</template>
