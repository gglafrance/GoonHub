<script setup lang="ts">
// Source tab of the watch page: the torrents the files of this scene come from (state, ratio,
// seeding time, how each file is linked), with Start / Stop for torrents:manage holders.
import type { TorrentSourceItem } from '~/types/torrentLink';
import type { SceneTorrentSource } from '~/composables/useSceneTorrentSource';
import { SCENE_TORRENT_SOURCE_KEY } from '~/composables/useSceneTorrentSource';

const source = inject<SceneTorrentSource | undefined>(SCENE_TORRENT_SOURCE_KEY, undefined);
const torrents = computed(() => source?.torrents.value ?? []);

const api = useApiTorrents();
const perms = useMyPermissions();
const canManage = computed(() => perms.has('torrents:manage'));
const { formatSize } = useFormatter();
const busyId = ref<number | null>(null);
const error = ref('');

const stopped = (t: TorrentSourceItem) => torrentStateGroup(t.state) === 'stopped';

async function toggle(t: TorrentSourceItem) {
    busyId.value = t.id;
    error.value = '';
    try {
        await api.bulkAction(stopped(t) ? 'start' : 'stop', [t.id]);
        // qBittorrent applies the change on its next sync
        await new Promise((r) => setTimeout(r, 1200));
        await source?.reload();
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Action failed';
    } finally {
        busyId.value = null;
    }
}
</script>

<template>
    <div class="space-y-3">
        <p v-if="source?.loading.value && !torrents.length" class="text-dim text-xs">Loading...</p>
        <p v-if="error" class="text-lava text-xs">{{ error }}</p>
        <div
            v-for="t in torrents"
            :key="t.id"
            class="border-border bg-surface/40 rounded-lg border p-3"
        >
            <div class="flex flex-wrap items-start justify-between gap-2">
                <div class="min-w-0 flex-1">
                    <NuxtLink
                        :to="`/torrents/${t.id}`"
                        class="hover:text-lava block truncate text-xs font-medium text-white"
                        :title="t.name"
                    >
                        {{ t.name }}
                    </NuxtLink>
                    <div
                        class="text-dim mt-1 flex flex-wrap items-center gap-x-2 gap-y-1 text-[11px]
                            tabular-nums"
                    >
                        <span
                            class="rounded-full border px-2 py-px text-[10px]"
                            :class="torrentStateClasses(t.state, !t.in_client)"
                        >
                            {{ torrentStateLabel(t.state, !t.in_client) }}
                        </span>
                        <span v-if="t.tracker_host">{{ t.tracker_host }}</span>
                        <span>{{ Math.floor(t.progress * 1000) / 10 }}%</span>
                        <span>ratio {{ formatRatio(t.ratio) }}</span>
                        <span>seeded {{ formatSeedingTime(t.seeding_time) }}</span>
                        <span v-if="t.uploaded !== undefined">
                            {{ formatSize(t.uploaded) }} uploaded
                        </span>
                        <span v-if="t.category">{{ t.category }}</span>
                    </div>
                </div>
                <button
                    v-if="canManage && t.in_client"
                    type="button"
                    class="border-border text-muted hover:border-lava/30 flex shrink-0 items-center
                        gap-1 rounded-md border px-2 py-1 text-[11px] transition-colors
                        hover:text-white disabled:opacity-40"
                    :disabled="busyId === t.id"
                    @click="toggle(t)"
                >
                    <Icon :name="stopped(t) ? 'heroicons:play' : 'heroicons:pause'" size="12" />
                    {{ stopped(t) ? 'Start' : 'Stop' }}
                </button>
            </div>
            <ul v-if="t.files.length" class="mt-2 space-y-1">
                <li
                    v-for="f in t.files"
                    :key="f.index"
                    class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px]"
                >
                    <span class="text-fg min-w-0 truncate" :title="f.path">{{ f.path }}</span>
                    <TorrentsLinkBadge :method="f.link_method" :level="f.link_level" />
                    <span
                        v-if="f.is_copy"
                        class="rounded border border-white/10 px-1 text-[10px] text-amber-400"
                        title="This file is a copy of the scene, not its main file"
                    >
                        Copy
                    </span>
                    <span v-if="f.priority === 0" class="text-dim text-[10px]">skipped</span>
                    <span
                        v-if="f.local_path"
                        class="text-dim w-full truncate font-mono text-[10px]"
                        :title="f.local_path"
                    >
                        {{ f.local_path }}
                    </span>
                </li>
            </ul>
        </div>
    </div>
</template>
