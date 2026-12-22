<script setup lang="ts">
import type { HomepageSection, HomepageSectionData } from '~/types/homepage';

// on_tv_now widget (docs/TV_CHANNELS.md): what is on the TV channels. Hidden while the TV is off
// (useHomepageSectionAccess); the channels come from the TV store, kept up to date while shown.
const props = defineProps<{
    section: HomepageSection;
    data: HomepageSectionData<{ available?: boolean }>;
}>();

const tv = useTvStore();
const limit = computed(() => Math.min(Math.max(props.section.limit || 6, 1), 24));
const channels = computed(() => tv.channels.slice(0, limit.value));

let unfollow: (() => void) | null = null;
onMounted(() => (unfollow = tv.follow()));
onBeforeUnmount(() => unfollow?.());
</script>

<template>
    <div>
        <div v-if="!tv.loaded && !tv.error" class="flex justify-center py-8">
            <LoadingSpinner />
        </div>
        <HomepageWidgetsScenesEmpty
            v-else-if="channels.length === 0"
            icon="heroicons:tv"
            :message="tv.error || 'There is no channel yet.'"
        />
        <div v-else class="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
            <NuxtLink
                v-for="c in channels"
                :key="c.id"
                :to="{ path: TV_PATH, query: { ch: String(c.number) } }"
                class="group border-border hover:border-border-hover bg-surface overflow-hidden
                    rounded-xl border transition-colors"
            >
                <div class="relative aspect-video bg-black">
                    <img
                        v-if="entryThumbnail(c.now)"
                        :src="entryThumbnail(c.now)"
                        alt=""
                        loading="lazy"
                        class="h-full w-full object-contain transition-opacity
                            group-hover:opacity-80"
                    />
                    <div v-else class="flex h-full items-center justify-center">
                        <TvChannelLogo :channel="c" :size="40" />
                    </div>
                    <span
                        class="absolute top-1.5 left-1.5 rounded bg-black/70 px-1.5 py-0.5 font-mono
                            text-[11px] font-semibold text-white"
                    >
                        {{ c.number }}
                    </span>
                    <span v-if="c.now" class="absolute inset-x-0 bottom-0 block h-0.5 bg-white/20">
                        <span
                            class="bg-lava block h-full"
                            :style="{ width: `${entryProgress(c.now, tv.time) * 100}%` }"
                        />
                    </span>
                </div>
                <div class="p-2">
                    <p class="truncate text-xs font-semibold text-white">{{ c.name }}</p>
                    <p class="text-dim truncate text-[11px]">{{ entryTitle(c.now) }}</p>
                </div>
            </NuxtLink>
        </div>
    </div>
</template>
