<script setup lang="ts">
import type { Announcement } from '~/types/whatsNew';

// One announcement: title, author and date, then its text (mini markdown, HTML escaped).
const props = defineProps<{
    announcement: Announcement;
    showUnread?: boolean;
}>();

const html = computed(() => renderMiniMarkdown(props.announcement.body));
const edited = computed(() =>
    wasEdited(props.announcement.created_at, props.announcement.updated_at),
);
</script>

<template>
    <article
        class="border-lava/20 from-lava/8 relative overflow-hidden rounded-xl border bg-linear-to-br
            to-transparent p-4"
    >
        <div class="flex items-start gap-3">
            <div
                class="border-lava/25 bg-lava/10 text-lava flex h-9 w-9 shrink-0 items-center
                    justify-center rounded-lg border"
            >
                <Icon name="heroicons:megaphone" size="18" />
            </div>
            <div class="min-w-0 flex-1">
                <h4 class="flex items-center gap-1.5 text-[13px] font-semibold text-white">
                    <span class="min-w-0 break-words">{{ announcement.title }}</span>
                    <span
                        v-if="showUnread && announcement.unread"
                        class="bg-lava h-1.5 w-1.5 shrink-0 rounded-full
                            shadow-[0_0_6px_color-mix(in_srgb,var(--color-lava)_70%,transparent)]"
                        title="New for you"
                        aria-label="New for you"
                    />
                </h4>
                <div class="text-dim mt-0.5 flex flex-wrap items-center gap-x-1.5 text-[11px]">
                    <span>Announcement</span>
                    <template v-if="announcement.author">
                        <span aria-hidden="true">·</span>
                        <span>by {{ announcement.author }}</span>
                    </template>
                    <span aria-hidden="true">·</span>
                    <NuxtTime :datetime="announcement.created_at" relative />
                    <span v-if="edited" class="text-white/40">(edited)</span>
                </div>
                <!-- eslint-disable-next-line vue/no-v-html -->
                <div
                    v-if="html"
                    class="mt-2 space-y-1.5 text-xs leading-relaxed break-words text-white/75"
                    v-html="html"
                />
            </div>
        </div>
    </article>
</template>
