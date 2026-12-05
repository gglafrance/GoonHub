<script setup lang="ts">
import type { WhatsNewEntry } from '~/types/whatsNew';

// One changelog entry, as a card (the new features of the page) or as a compact row (the
// improvements and fixes, and every entry of the window). The icon is the entry's own, or the
// icon of its category; the text is mini markdown (escaped); the link opens a page of the app.
const props = withDefaults(
    defineProps<{
        entry: WhatsNewEntry;
        variant?: 'card' | 'row';
        /** Mark it as new for the user (the page; the window only lists unread entries) */
        showUnread?: boolean;
    }>(),
    { variant: 'row', showUnread: false },
);
const emit = defineEmits<{ navigate: [] }>();

const meta = computed(() => categoryMeta(props.entry.category));
const icon = computed(() => entryIcon(props.entry));
const html = computed(() => renderMiniMarkdown(props.entry.description));
const link = computed(() => (isAppPath(props.entry.link) ? props.entry.link : null));
const isNew = computed(() => props.showUnread && props.entry.unread);
</script>

<template>
    <!-- Card -->
    <article
        v-if="variant === 'card'"
        class="group bg-panel/60 relative flex flex-col rounded-xl border p-4 transition-colors"
        :class="isNew ? 'border-lava/30' : 'border-border hover:border-white/20'"
    >
        <div class="flex items-start gap-3">
            <span
                class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border"
                :class="meta.tile"
            >
                <Icon :name="icon" size="18" />
            </span>
            <div class="min-w-0 flex-1 pt-0.5">
                <div class="flex items-start gap-2">
                    <h4 class="min-w-0 flex-1 text-[13px] leading-snug font-semibold text-white">
                        {{ entry.title }}
                    </h4>
                    <span
                        v-if="isNew"
                        class="border-lava/30 bg-lava/10 text-lava shrink-0 rounded-full border
                            px-1.5 py-px text-[9px] font-semibold tracking-wider uppercase"
                    >
                        New for you
                    </span>
                </div>
            </div>
        </div>
        <!-- eslint-disable-next-line vue/no-v-html -->
        <div class="text-dim mt-2.5 space-y-1.5 text-xs leading-relaxed" v-html="html" />
        <div v-if="link" class="mt-auto pt-3">
            <NuxtLink
                :to="link"
                class="text-lava inline-flex items-center gap-1 text-[11px] font-medium
                    hover:underline"
                @click="emit('navigate')"
            >
                {{ entry.link_label || 'Open' }}
                <Icon
                    name="heroicons:arrow-right"
                    size="12"
                    class="transition-transform group-hover:translate-x-0.5"
                />
            </NuxtLink>
        </div>
    </article>

    <!-- Row -->
    <article v-else class="flex items-start gap-3 py-3">
        <span
            class="mt-px flex h-7 w-7 shrink-0 items-center justify-center rounded-md border"
            :class="meta.tile"
        >
            <Icon :name="icon" size="15" />
        </span>
        <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5">
                <h4 class="text-[13px] leading-snug font-semibold text-white">
                    {{ entry.title }}
                </h4>
                <span
                    v-if="isNew"
                    class="bg-lava h-1.5 w-1.5 shrink-0 self-center rounded-full
                        shadow-[0_0_6px_color-mix(in_srgb,var(--color-lava)_70%,transparent)]"
                    title="New for you"
                    aria-label="New for you"
                />
            </div>
            <!-- eslint-disable-next-line vue/no-v-html -->
            <div class="text-dim mt-0.5 space-y-1.5 text-xs leading-relaxed" v-html="html" />
            <NuxtLink
                v-if="link"
                :to="link"
                class="text-lava mt-1.5 inline-flex items-center gap-1 text-[11px] font-medium
                    hover:underline"
                @click="emit('navigate')"
            >
                {{ entry.link_label || 'Open' }}
                <Icon name="heroicons:arrow-right" size="12" />
            </NuxtLink>
        </div>
    </article>
</template>
