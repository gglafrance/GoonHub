<script setup lang="ts">
import type { SceneTracklist } from '~/composables/useSceneTracklist';
import { SCENE_TRACKLIST_KEY } from '~/composables/useSceneTracklist';
import type { Marker } from '~/types/marker';

// Tracklist tab (docs/TRACKLISTS.md): the scenes a compilation is made of, the compilations a
// scene appears in, and the scenes sharing a passage when nothing tells which one uses the other
const tracklist = inject<SceneTracklist>(SCENE_TRACKLIST_KEY);
const getPlayerTime = inject<() => number>('getPlayerTime', () => 0);
const seekToTime = inject<(time: number) => void>('seekToTime');
const playMarker =
    inject<(marker: Pick<Marker, 'timestamp' | 'end_timestamp'>) => void>('playMarker');

const perms = useMyPermissions();
const canEdit = computed(() => perms.has('tracklist:edit'));
const list = computed(() => tracklist?.list.value ?? null);
const rows = computed(() => (list.value ? tracklistRows(list.value) : []));

const message = ref('');
const error = ref('');
const report = (text: string, failed = false) => {
    message.value = failed ? '' : text;
    error.value = failed ? text : '';
};

// The part being played
const active = ref(-1);
const refreshActive = () => {
    active.value = activeTracklistRow(rows.value, getPlayerTime());
};
const { start, stop } = usePollingTimer(refreshActive, 500);
onActivated(start);
onDeactivated(stop);

const seek = (time: number) => {
    // a point, not a range: no A-B loop
    if (playMarker) playMarker({ timestamp: time, end_timestamp: null });
    else seekToTime?.(time);
    window.scrollTo({ top: 0, behavior: 'smooth' });
    document.getElementById('video-player')?.focus();
};

const toHide = ref<number[] | null>(null);
const hide = async () => {
    const ids = toHide.value;
    toHide.value = null;
    if (!ids) return;
    try {
        await useApiTracklist().hideSegments(ids);
        report('Hidden for everyone. It can be restored in Settings > Tracklists');
        await tracklist?.reload();
    } catch (e: unknown) {
        report(e instanceof Error ? e.message : 'Failed to hide the entry', true);
    }
};
</script>

<template>
    <div class="space-y-4 text-[11px]">
        <p v-if="message" class="text-emerald" role="status">{{ message }}</p>
        <p v-if="error" class="text-lava" role="alert">{{ error }}</p>

        <section v-if="list && list.entries.length" aria-label="Tracklist">
            <WatchTracklistHeader :list="list" class="mb-2" @report="report" />
            <ol class="space-y-1.5">
                <li v-for="(row, i) in rows" :key="`${row.kind}-${row.start}`">
                    <WatchTracklistEntry
                        v-if="row.kind === 'entry'"
                        :entry="row.entry"
                        :active="i === active"
                        :can-hide="canEdit"
                        @seek="seek"
                        @hide="toHide = $event"
                    />
                    <button
                        v-else
                        class="border-border text-dim hover:border-border-hover flex w-full
                            items-center gap-3 rounded-lg border border-dashed px-2 py-1.5 text-left
                            transition-colors hover:text-white"
                        :class="{ 'border-lava/40 text-white': i === active }"
                        title="Nothing in the library matches here. It may hold several parts"
                        @click="seek(row.start)"
                    >
                        <span class="font-mono">{{ formatSegmentRange(row.start, row.end) }}</span>
                        <span>Not identified</span>
                    </button>
                </li>
            </ol>
        </section>

        <WatchTracklistOthers
            v-if="list && list.appearances.length"
            title="Appears in"
            hint="Compilations using parts of this video"
            :others="list.appearances"
            :can-hide="canEdit"
            @seek="seek"
            @hide="toHide = $event"
        />

        <WatchTracklistOthers
            v-if="list && list.shared.length"
            title="Shares passages with"
            hint="The passages match, but nothing tells which video uses the other."
            :others="list.shared"
            :can-hide="canEdit"
            show-relation
            @seek="seek"
            @hide="toHide = $event"
        />

        <WatchTracklistKind
            v-if="canEdit && list && (tracklistCount(list) || list.is_compilation !== null)"
            :list="list"
            @report="report"
        />

        <WatchTracklistEmpty v-if="!tracklistCount(list)" @report="report" />

        <UiConfirmModal
            :visible="toHide !== null"
            title="Hide this match for everyone?"
            confirm-label="Hide"
            icon="heroicons:eye-slash"
            @close="toHide = null"
            @confirm="hide"
        >
            <p>
                Use it for wrong matches. A new analysis does not bring it back; another match of
                the same part may take its place. It can be restored in Settings &gt; Tracklists.
            </p>
        </UiConfirmModal>
    </div>
</template>
