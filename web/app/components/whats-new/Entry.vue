<script setup lang="ts">
import type { WhatsNewEntry } from '~/types/whatsNew';

// One changelog entry: category pill, title, short text (mini markdown, escaped) and the
// optional link into the app. `unread` marks it as new for the user (a dot).
const props = defineProps<{
    entry: WhatsNewEntry;
    /** Show the unread dot (the page; the window only lists unread entries) */
    showUnread?: boolean;
}>();
const emit = defineEmits<{ navigate: [] }>();

const meta = computed(() => categoryMeta(props.entry.category));
const html = computed(() => renderMiniMarkdown(props.entry.description));
const link = computed(() => (isAppPath(props.entry.link) ? props.entry.link : null));
</script>

<template>
    <article
        class="border-border relative rounded-lg border bg-white/2 p-3 transition-colors"
        :class="showUnread && entry.unread ? 'border-lava/25 bg-lava/3' : ''"
    >
        <div class="flex items-start gap-2.5">
            <span
                class="mt-0.5 inline-flex shrink-0 items-center gap-1 rounded-full border px-1.5
                    py-0.5 text-[10px] font-semibold tracking-wide uppercase"
                :class="meta.pill"
            >
                <Icon :name="meta.icon" size="11" />
                {{ meta.label }}
            </span>
            <div class="min-w-0 flex-1">
                <h4 class="flex items-center gap-1.5 text-[13px] font-semibold text-white">
                    <span class="min-w-0">{{ entry.title }}</span>
                    <span
                        v-if="showUnread && entry.unread"
                        class="bg-lava h-1.5 w-1.5 shrink-0 rounded-full
                            shadow-[0_0_6px_rgba(255,77,77,0.7)]"
                        title="New for you"
                        aria-label="New for you"
                    />
                </h4>
                <!-- eslint-disable-next-line vue/no-v-html -->
                <div class="text-dim mt-1 space-y-1.5 text-xs leading-relaxed" v-html="html" />
                <NuxtLink
                    v-if="link"
                    :to="link"
                    class="border-border hover:border-lava/40 hover:text-lava text-dim mt-2
                        inline-flex items-center gap-1 rounded-md border px-2 py-1 text-[11px]
                        transition-all"
                    @click="emit('navigate')"
                >
                    {{ entry.link_label || 'Open' }}
                    <Icon name="heroicons:arrow-right" size="12" />
                </NuxtLink>
            </div>
        </div>
    </article>
</template>
