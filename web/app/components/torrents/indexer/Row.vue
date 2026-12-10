<script setup lang="ts">
// One result: thumbnail (mouse wheel over it: the other pictures), title, tracker, categories,
// tags (click: filter on the tag), figures, age, freeleech and its qBittorrent state (green row
// when downloaded, progress bar while downloading, live). A click opens the details drawer.
import type { TrackerTorrent } from '~/types/trackerIndex';

const props = defineProps<{ torrent: TrackerTorrent; selected: boolean }>();
const emit = defineEmits<{ open: [t: TrackerTorrent]; tag: [tag: string] }>();

const { formatSize } = useFormatter();
const t = computed(() => props.torrent);
const pictures = computed(() =>
    (t.value.images ?? []).map((i) => i.thumb || i.full || '').filter(Boolean),
);
const picture = ref(0);
const thumbUrl = computed(() => pictures.value[picture.value] ?? '');
const thumbFailed = ref(false);
watch(pictures, () => (picture.value = 0));
watch(picture, () => (thumbFailed.value = false));
const wheelStep = useWheelStep((d) => {
    const n = pictures.value.length;
    picture.value = (picture.value + d + n) % n;
});
// the page scrolls as usual over a torrent with a single picture
const onWheel = (e: WheelEvent) => {
    if (pictures.value.length < 2) return;
    e.preventDefault();
    wheelStep(e);
};
const categories = computed(() =>
    [t.value.category_name || t.value.category, ...(t.value.subcategories ?? [])].filter(Boolean),
);
const tags = computed(() => (t.value.tags ?? []).slice(0, 8));
const moreTags = computed(() => Math.max(0, (t.value.tags?.length ?? 0) - tags.value.length));
const line = computed(() => t.value.description.replace(/\s+/g, ' ').trim().slice(0, 220));
const live = useTrackerClientLive();
const client = computed(() => live.clientOf(t.value));
const status = computed(() => (client.value ? trackerClientStatus(client.value) : null));
const rowClass = computed(() => {
    if (status.value?.kind === 'done') return 'bg-emerald/8 border-emerald';
    if (status.value) return 'bg-emerald/4 border-emerald/40 pb-4';
    return props.selected ? 'bg-lava/5 border-transparent' : 'border-transparent';
});
</script>

<template>
    <li
        class="group relative flex cursor-pointer gap-3 border-l-2 px-3 py-2 transition-colors
            hover:bg-white/3"
        :class="[rowClass, { 'ring-lava/30 ring-1 ring-inset': selected && status }]"
        tabindex="0"
        @click="emit('open', t)"
        @keydown.enter="emit('open', t)"
    >
        <div
            class="bg-surface border-border relative flex h-24 w-32 shrink-0 items-center
                justify-center overflow-hidden rounded-md border sm:h-32 sm:w-48"
            :title="pictures.length > 1 ? 'Mouse wheel: other pictures' : undefined"
            @wheel="onWheel"
        >
            <img
                v-if="thumbUrl && !thumbFailed"
                :src="thumbUrl"
                alt=""
                loading="lazy"
                decoding="async"
                class="h-full w-full object-cover"
                @error="thumbFailed = true"
            />
            <Icon v-else name="heroicons:photo" size="18" class="text-dim" />
            <span
                v-if="pictures.length > 1"
                class="absolute right-0.5 bottom-0.5 rounded bg-black/70 px-1 text-[9px]
                    text-white/80 tabular-nums"
            >
                {{ picture + 1 }}/{{ pictures.length }}
            </span>
        </div>
        <div class="min-w-0 flex-1">
            <div class="flex items-start gap-2">
                <p
                    class="min-w-0 flex-1 text-xs font-medium break-words text-white
                        group-hover:underline"
                >
                    {{ t.title }}
                </p>
                <span
                    v-if="t.freeleech"
                    class="border-emerald/40 text-emerald shrink-0 rounded-full border px-1.5
                        text-[10px]"
                >
                    Freeleech
                </span>
                <NuxtLink
                    v-if="client && status"
                    :to="`/torrents/${client.id}`"
                    class="shrink-0 rounded-full border px-1.5 text-[10px] tabular-nums"
                    :class="
                        status.kind === 'stopped'
                            ? 'border-border text-muted hover:text-white'
                            : 'border-emerald/40 text-emerald hover:bg-emerald/10'
                    "
                    :title="`In qBittorrent: ${client.name}`"
                    @click.stop
                >
                    {{ status.label }}
                </NuxtLink>
            </div>
            <p class="text-dim mt-0.5 flex flex-wrap items-center gap-x-2 text-[10px]">
                <span class="bg-surface border-border rounded border px-1 text-white/70">
                    {{ t.tracker_name || t.tracker }}
                </span>
                <span v-if="categories.length">{{ categories.join(' / ') }}</span>
                <span class="tabular-nums">{{ formatSize(t.size) }}</span>
                <span class="tabular-nums" title="Seeders / leechers">
                    <span :class="t.seeders > 0 ? 'text-emerald' : 'text-lava'">{{
                        t.seeders
                    }}</span>
                    / {{ t.leechers }}
                </span>
                <span class="tabular-nums" title="Snatched">{{ t.snatched }} snatched</span>
                <NuxtTime v-if="t.added_at" :datetime="t.added_at" relative />
            </p>
            <p v-if="line" class="text-dim mt-0.5 truncate text-[11px]">{{ line }}</p>
            <div v-if="tags.length" class="mt-1 flex flex-wrap gap-1">
                <button
                    v-for="tag in tags"
                    :key="tag"
                    type="button"
                    class="border-border text-muted hover:border-lava/40 hover:text-lava
                        rounded-full border px-1.5 text-[10px]"
                    :title="`Only torrents tagged ${tag}`"
                    @click.stop="emit('tag', tag)"
                >
                    {{ tag }}
                </button>
                <span v-if="moreTags" class="text-dim text-[10px]">+{{ moreTags }}</span>
            </div>
        </div>
        <div
            v-if="client && status && status.kind !== 'done'"
            class="text-emerald absolute right-3 bottom-1 text-[10px] tabular-nums"
        >
            {{ status.percent }}%<template v-if="client.dlspeed > 0">
                · {{ formatSpeed(client.dlspeed) }}</template
            >
        </div>
        <div
            v-if="status && status.kind !== 'done'"
            class="bg-emerald/15 absolute inset-x-0 bottom-0 h-0.5"
            aria-hidden="true"
        >
            <div
                class="bg-emerald h-full transition-all"
                :style="{ width: `${status.percent}%` }"
            />
        </div>
    </li>
</template>
