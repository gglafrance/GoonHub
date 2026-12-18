<script setup lang="ts">
// Peek badge of a video in the Files tab (FileTree badges slot, torrents:preview): the state of
// its peek with the first frame once ready, or a "Peek" button for a video not downloaded.
import type { FileTreeFile } from '~/utils/torrentFileTree';

const props = defineProps<{ torrentId: number; file: FileTreeFile; live: boolean }>();

const perms = useMyPermissions();
const peeks = useTorrentPeeks(props.torrentId);
const isVideo = computed(() => isVideoPath(props.file.path));
const peek = computed(() => peeks.peekOf(props.file.index));
const busy = ref(false);

let timer: ReturnType<typeof setInterval> | null = null;
watch(
    () => peekRunning(peek.value),
    (run) => {
        if (timer) clearInterval(timer);
        timer = run ? setInterval(() => peeks.refresh(), 3000) : null;
    },
    { immediate: true },
);
onMounted(() => {
    if (isVideo.value) peeks.ensure();
});
onBeforeUnmount(() => timer && clearInterval(timer));

async function start() {
    busy.value = true;
    try {
        await peeks.peek(props.file.index);
    } catch {
        await peeks.refresh();
    } finally {
        busy.value = false;
    }
}
</script>

<template>
    <template v-if="isVideo && perms.has('torrents:preview')">
        <NuxtLink
            v-if="peek"
            :to="`/torrents/${torrentId}?tab=previews`"
            class="flex items-center gap-1 rounded-full border px-1.5 py-px text-[10px]"
            :class="annotationToneClasses(peekTone(peek.status))"
            :title="peek.error || 'Peek: open the Previews tab'"
        >
            <img
                v-if="peek.status === 'ready' && peek.frames > 0"
                :src="
                    torrentPeekFrameUrl(
                        torrentId,
                        file.index,
                        0,
                        peek.finished_at ?? peek.updated_at,
                    )
                "
                alt=""
                class="h-3.5 w-auto rounded-sm"
            />
            {{ peekLabel(peek) }}
        </NuxtLink>
        <button
            v-else-if="live && (file.progress ?? 0) < 1"
            type="button"
            class="text-dim border-border rounded-full border px-1.5 py-px text-[10px]
                hover:text-white disabled:opacity-40"
            :disabled="busy"
            title="Download the beginning of the video and extract a few frames"
            @click.stop="start"
        >
            Peek
        </button>
    </template>
</template>
