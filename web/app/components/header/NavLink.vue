<script setup lang="ts">
import type { NavItemDef } from '~/utils/navRegistry';

// A page link of the header: icon only on mobile, icon + label from sm, with the item's live
// count pill if it has one (e.g. the public lobbies next to Together).
const props = defineProps<{ item: NavItemDef }>();
const { badge: badgeFor } = useHeaderItems();
const badge = computed(() => badgeFor(props.item.id));
</script>

<template>
    <NuxtLink
        :to="item.to!"
        class="text-dim relative flex shrink-0 items-center justify-center rounded-md px-2 py-1.5
            text-[11px] font-medium transition-all hover:bg-white/5 hover:text-white
            sm:justify-start sm:gap-1.5 sm:px-2.5 sm:py-1"
        active-class="!text-lava bg-lava/10"
        :title="badge ? `${item.label} (${badge.title})` : item.label"
    >
        <Icon :name="item.icon" size="18" class="sm:!h-3.5 sm:!w-3.5" />
        <span class="hidden sm:inline">{{ item.label }}</span>
        <span
            v-if="badge"
            class="absolute top-0 right-0.5 flex h-3.5 min-w-3.5 items-center justify-center
                rounded-full border px-1 font-mono text-[9px] leading-none font-semibold sm:static
                sm:h-4 sm:min-w-4"
            :class="
                badge.quiet
                    ? 'border-white/15 bg-white/5 text-white/70'
                    : 'border-lava/30 bg-lava/15 text-lava'
            "
            :aria-label="badge.title"
        >
            {{ badge.text }}
        </span>
    </NuxtLink>
</template>
