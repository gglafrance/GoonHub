<script setup lang="ts">
// Trackers tab: the trackers of the torrent in qBittorrent. Full announce URLs (passkeys) only
// with torrents:trackers; otherwise the hosts.
import type { TorrentDetail, TorrentTrackerItem } from '~/types/torrents';

const props = defineProps<{ torrent: TorrentDetail }>();

const api = useApiTorrents();
const trackers = ref<TorrentTrackerItem[]>([]);
const loading = ref(true);
const error = ref('');

const STATUS: Record<number, { label: string; cls: string }> = {
    0: { label: 'Disabled', cls: 'text-dim' },
    1: { label: 'Not contacted', cls: 'text-dim' },
    2: { label: 'Working', cls: 'text-emerald' },
    3: { label: 'Updating', cls: 'text-amber-400' },
    4: { label: 'Not working', cls: 'text-lava' },
};

onMounted(async () => {
    try {
        trackers.value = (await api.getTrackers(props.torrent.id)).trackers;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the trackers';
    } finally {
        loading.value = false;
    }
});
</script>

<template>
    <div class="glass-panel p-4">
        <div v-if="loading" class="text-dim py-6 text-center text-xs">Loading...</div>
        <p v-else-if="error" class="text-lava text-xs">{{ error }}</p>
        <p v-else-if="trackers.length === 0" class="text-dim py-6 text-center text-xs">
            No trackers (the torrent is not in qBittorrent)
        </p>
        <div v-else class="overflow-x-auto">
            <table class="w-full text-left text-xs">
                <thead>
                    <tr
                        class="text-dim border-border border-b text-[10px] tracking-wider uppercase"
                    >
                        <th class="pr-3 pb-2 font-medium">Tracker</th>
                        <th class="pr-3 pb-2 font-medium">Status</th>
                        <th class="pr-3 pb-2 text-right font-medium">Tier</th>
                        <th class="pr-3 pb-2 text-right font-medium">Peers</th>
                        <th class="pr-3 pb-2 text-right font-medium">Seeds</th>
                        <th class="pb-2 font-medium">Message</th>
                    </tr>
                </thead>
                <tbody>
                    <tr v-for="(tr, i) in trackers" :key="i" class="border-border/50 border-b">
                        <td class="max-w-80 truncate py-2 pr-3 text-white" :title="tr.url">
                            {{ tr.url }}
                        </td>
                        <td class="py-2 pr-3" :class="STATUS[tr.status]?.cls ?? 'text-dim'">
                            {{ STATUS[tr.status]?.label ?? tr.status }}
                        </td>
                        <td class="text-dim py-2 pr-3 text-right tabular-nums">
                            {{ tr.tier >= 0 ? tr.tier : '' }}
                        </td>
                        <td class="text-dim py-2 pr-3 text-right tabular-nums">
                            {{ tr.num_peers >= 0 ? tr.num_peers : '' }}
                        </td>
                        <td class="text-dim py-2 pr-3 text-right tabular-nums">
                            {{ tr.num_seeds >= 0 ? tr.num_seeds : '' }}
                        </td>
                        <td class="text-dim py-2">{{ tr.msg }}</td>
                    </tr>
                </tbody>
            </table>
        </div>
    </div>
</template>
