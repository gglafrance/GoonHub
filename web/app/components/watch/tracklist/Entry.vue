<script setup lang="ts">
import type { TracklistEntry } from '~/types/tracklist';

// A part of a compilation and the scene it comes from, its copies and the other candidates
const props = defineProps<{ entry: TracklistEntry; active: boolean; canHide: boolean }>();
const emit = defineEmits<{ seek: [time: number]; hide: [segmentIds: number[]] }>();

const showMore = ref(false);
const more = computed(() => props.entry.copies.length + props.entry.alternatives.length);
const moreLabel = computed(() => {
    const parts = [];
    const { copies, alternatives } = props.entry;
    if (copies.length) parts.push(`${copies.length} ${copies.length === 1 ? 'copy' : 'copies'}`);
    if (alternatives.length)
        parts.push(
            `${alternatives.length} other ${alternatives.length === 1 ? 'match' : 'matches'}`,
        );
    return parts.join(', ');
});
</script>

<template>
    <div
        class="bg-surface rounded-lg border p-2 transition-colors"
        :class="active ? 'border-lava/50 bg-lava/5' : 'border-border hover:border-border-hover'"
        :aria-current="active || undefined"
    >
        <div class="flex gap-3">
            <WatchTracklistThumb :scene="entry.scene" :at="entry.scene_start" />
            <div class="min-w-0 flex-1 space-y-1">
                <button
                    class="font-mono transition-colors hover:text-white"
                    :class="active ? 'text-lava' : 'text-lava/80'"
                    title="Play this part"
                    @click="emit('seek', entry.start)"
                >
                    {{ formatSegmentRange(entry.start, entry.end) }}
                </button>
                <NuxtLink
                    :to="sceneAtLink(entry.scene.id, entry.scene_start)"
                    class="hover:text-lava block truncate font-medium text-white transition-colors"
                    :title="entry.scene.title"
                >
                    {{ entry.scene.title }}
                </NuxtLink>
                <div class="text-dim flex flex-wrap items-center gap-x-2 gap-y-0.5">
                    <span>
                        from
                        <span class="font-mono">{{
                            formatSegmentRange(entry.scene_start, entry.scene_end)
                        }}</span>
                    </span>
                    <span :title="matchTypeText(entry.match_type)">
                        {{ formatConfidence(entry.confidence) }}
                    </span>
                    <button
                        v-if="more"
                        class="underline-offset-2 hover:text-white hover:underline"
                        :aria-expanded="showMore"
                        @click="showMore = !showMore"
                    >
                        {{ moreLabel }}
                    </button>
                </div>
            </div>
            <button
                v-if="canHide"
                class="text-dim hover:text-lava self-start p-1 transition-colors"
                title="Wrong match: hide it for everyone"
                aria-label="Hide this match"
                @click="emit('hide', entrySegmentIds(entry))"
            >
                <Icon name="heroicons:eye-slash" size="14" />
            </button>
        </div>

        <ul v-if="showMore" class="border-border mt-2 space-y-1 border-t pt-2">
            <li
                v-for="(match, i) in [...entry.copies, ...entry.alternatives]"
                :key="match.scene.id"
                class="flex items-center gap-2"
            >
                <span class="text-dim w-16 shrink-0">{{
                    i < entry.copies.length ? 'Copy' : 'Or maybe'
                }}</span>
                <NuxtLink
                    :to="sceneAtLink(match.scene.id, match.scene_start)"
                    class="hover:text-lava min-w-0 flex-1 truncate text-white/80 transition-colors"
                    :title="match.scene.title"
                >
                    {{ match.scene.title }}
                </NuxtLink>
                <span class="text-dim shrink-0 font-mono">
                    {{ formatMarkerTime(match.scene_start) }}
                </span>
                <button
                    v-if="canHide && i >= entry.copies.length"
                    class="text-dim hover:text-lava p-1"
                    title="Wrong match: hide it for everyone"
                    aria-label="Hide this match"
                    @click="emit('hide', match.segment_ids)"
                >
                    <Icon name="heroicons:eye-slash" size="12" />
                </button>
            </li>
        </ul>
    </div>
</template>
