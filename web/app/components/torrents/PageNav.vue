<script setup lang="ts">
// Sub-navigation of the torrent pages, from the registry utils/torrentPages.ts (features add
// their page there). Hidden when there is only one page. Followed by the "qBittorrent is
// slow" hint.
const perms = useMyPermissions();
const route = useRoute();
const pages = computed(() => visibleTorrentPages(perms.has));
const active = computed(() => activeTorrentPage(route.path, pages.value)?.id);
</script>

<template>
    <nav v-if="pages.length > 1" class="border-border mb-4 flex gap-1 overflow-x-auto border-b">
        <NuxtLink
            v-for="p in pages"
            :key="p.id"
            :to="p.to"
            class="-mb-px flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-1.5 text-xs
                font-medium transition-colors"
            :class="
                active === p.id
                    ? 'border-lava text-white'
                    : 'text-dim border-transparent hover:text-white'
            "
        >
            <Icon :name="p.icon" size="13" />
            {{ p.label }}
        </NuxtLink>
    </nav>
    <TorrentsSlowHint />
</template>
