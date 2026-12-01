<script setup lang="ts">
// "Follow on RSS" button of the actor page (torrents:rss): hidden without the permission or
// while the qBittorrent integration is off (the follow lookup fails).
import type { TorrentRssFollow } from '~/types/torrentRss';

const props = defineProps<{ actorId: number; actorName: string }>();

const perms = useMyPermissions();
const api = useApiTorrentRss();
const available = ref(false);
const follow = ref<TorrentRssFollow | null>(null);
const open = ref(false);

async function load() {
    if (!perms.has('torrents:rss')) return;
    try {
        follow.value = (await api.followOfActor(props.actorId)).follow;
        available.value = true;
    } catch {
        available.value = false;
    }
}

onMounted(load);
watch(() => props.actorId, load);
</script>

<template>
    <span v-if="available">
        <button
            type="button"
            class="flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px]
                transition-colors"
            :class="
                follow
                    ? 'border-lava/30 bg-lava/5 text-lava'
                    : 'border-border text-dim hover:border-lava/30 hover:text-white'
            "
            :title="follow ? `RSS rule: ${follow.rule_name}` : 'Download new releases through RSS'"
            @click="open = true"
        >
            <Icon name="heroicons:rss" size="11" />
            {{ follow ? 'Followed on RSS' : 'Follow on RSS' }}
        </button>
        <TorrentsRssFollowModal
            v-if="open"
            :actor-id="actorId"
            :actor-name="actorName"
            :follow="follow"
            @close="open = false"
            @saved="
                follow = $event;
                open = false;
            "
        />
    </span>
</template>
