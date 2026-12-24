<script setup lang="ts">
import type { SceneTracklist } from '~/composables/useSceneTracklist';
import { SCENE_TRACKLIST_KEY } from '~/composables/useSceneTracklist';
import type { Marker } from '~/types/marker';

// Tracklist tab (docs/TRACKLISTS.md): the scenes a compilation is made of, the compilations a
// scene appears in, and the scenes sharing a passage when nothing tells which one uses the other
const tracklist = inject<SceneTracklist>(SCENE_TRACKLIST_KEY);
const seekToTime = inject<(time: number) => void>('seekToTime');
const playMarker =
    inject<(marker: Pick<Marker, 'timestamp' | 'end_timestamp'>) => void>('playMarker');

const perms = useMyPermissions();
const canEdit = computed(() => perms.has('tracklist:edit'));
const list = computed(() => tracklist?.list.value ?? null);

const message = ref('');
const error = ref('');
const report = (text: string, failed = false) => {
    message.value = failed ? '' : text;
    error.value = failed ? text : '';
};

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
        report('Hidden for everyone. It can be restored in Settings > Library > Tracklists');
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
            <WatchTracklistParts
                :list="list"
                :can-hide="canEdit"
                @seek="seek"
                @hide="toHide = $event"
            />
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
