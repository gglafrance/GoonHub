<script setup lang="ts">
// Header of the torrent page: name, state, progress, speeds and the actions.
import type { TorrentDetail } from '~/types/torrents';
import type { TorrentBulkAction } from '~/composables/api/useApiTorrents';

const props = defineProps<{ torrent: TorrentDetail }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrents();
const perms = useMyPermissions();
const router = useRouter();
const { formatSize } = useFormatter();

const t = computed(() => props.torrent);
const pct = computed(() => Math.floor(t.value.progress * 1000) / 10);
const stopped = computed(() => torrentStateGroup(t.value.state) === 'stopped');
const canManage = computed(() => perms.has('torrents:manage') && t.value.live);
const busy = ref(false);
const error = ref('');
const deleteOpen = ref(false);

async function act(action: TorrentBulkAction) {
    busy.value = true;
    error.value = '';
    try {
        await api.bulkAction(action, [t.value.id]);
        setTimeout(() => emit('changed'), 1200);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Action failed';
    } finally {
        busy.value = false;
    }
}

const btn =
    'border-border text-muted hover:border-lava/30 flex items-center gap-1 rounded-md border px-2 py-1 text-[11px] transition-colors hover:text-white disabled:opacity-40';
</script>

<template>
    <div class="glass-panel mb-4 p-4">
        <div class="flex flex-wrap items-start justify-between gap-3">
            <div class="min-w-0 flex-1">
                <h1 class="text-base font-bold break-words text-white">{{ t.name }}</h1>
                <div class="text-dim mt-1 flex flex-wrap items-center gap-2 text-xs tabular-nums">
                    <span
                        class="rounded-full border px-2 py-px text-[10px]"
                        :class="torrentStateClasses(t.state, t.removed)"
                    >
                        {{ torrentStateLabel(t.state, t.removed) }}
                    </span>
                    <span v-if="t.size !== undefined">{{ formatSize(t.size) }}</span>
                    <span v-if="t.dlspeed">{{ formatSpeed(t.dlspeed) }} down</span>
                    <span v-if="t.upspeed">{{ formatSpeed(t.upspeed) }} up</span>
                    <span v-if="formatEta(t.eta)">ETA {{ formatEta(t.eta) }}</span>
                    <span>ratio {{ formatRatio(t.ratio) }}</span>
                    <span>{{ t.num_seeds }} seeds, {{ t.num_leechs }} peers</span>
                    <span v-if="t.private" class="text-amber-400">private</span>
                </div>
            </div>
            <div class="flex flex-wrap gap-1.5">
                <template v-if="canManage">
                    <button
                        v-if="stopped"
                        type="button"
                        :class="btn"
                        :disabled="busy"
                        @click="act('start')"
                    >
                        <Icon name="heroicons:play" size="12" /> Start
                    </button>
                    <button v-else type="button" :class="btn" :disabled="busy" @click="act('stop')">
                        <Icon name="heroicons:stop" size="12" /> Stop
                    </button>
                    <button type="button" :class="btn" :disabled="busy" @click="act('recheck')">
                        <Icon name="heroicons:arrow-path" size="12" /> Recheck
                    </button>
                    <button type="button" :class="btn" :disabled="busy" @click="act('reannounce')">
                        <Icon name="heroicons:megaphone" size="12" /> Reannounce
                    </button>
                </template>
                <a
                    v-if="perms.has('torrents:trackers')"
                    :href="api.metainfoUrl(t.id)"
                    :class="btn"
                    download
                >
                    <Icon name="heroicons:document-arrow-down" size="12" /> .torrent
                </a>
                <button
                    v-if="perms.has('torrents:delete') && t.live"
                    type="button"
                    :class="[btn, 'hover:text-lava']"
                    @click="deleteOpen = true"
                >
                    <Icon name="heroicons:trash" size="12" /> Remove
                </button>
            </div>
        </div>
        <div class="mt-3 flex items-center gap-2">
            <span class="bg-border block h-2 flex-1 overflow-hidden rounded-full">
                <span
                    class="block h-full rounded-full transition-all"
                    :class="t.progress >= 1 ? 'bg-emerald' : 'bg-lava'"
                    :style="{ width: `${pct}%` }"
                />
            </span>
            <span class="text-dim w-12 text-right text-xs tabular-nums">{{ pct }}%</span>
        </div>
        <p v-if="error" class="text-lava mt-2 text-xs">{{ error }}</p>
        <TorrentsDeleteModal
            :visible="deleteOpen"
            :torrents="[t]"
            @close="deleteOpen = false"
            @deleted="router.push('/torrents')"
        />
    </div>
</template>
