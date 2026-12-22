<script setup lang="ts">
import type { TracklistOther } from '~/types/tracklist';

// Other scenes with the passages they share with the watched one
const props = defineProps<{
    title: string;
    hint: string;
    others: TracklistOther[];
    canHide: boolean;
    showRelation?: boolean;
}>();
const emit = defineEmits<{ seek: [time: number]; hide: [segmentIds: number[]] }>();

// A video used everywhere, or by a very long compilation, has hundreds of lines
const FEW = 20;
const FEW_PASSAGES = 5;
const all = ref(false);
const hasMore = computed(
    () => props.others.length > FEW || props.others.some((o) => o.passages.length > FEW_PASSAGES),
);
const shown = computed(() => (all.value ? props.others : props.others.slice(0, FEW)));
const passages = (other: TracklistOther) =>
    all.value ? other.passages : other.passages.slice(0, FEW_PASSAGES);
</script>

<template>
    <section :aria-label="title">
        <h4 class="mb-0.5 font-medium text-white">{{ title }}</h4>
        <p class="text-dim mb-2">{{ hint }}</p>
        <ul class="space-y-1.5">
            <li
                v-for="other in shown"
                :key="other.scene.id"
                class="bg-surface border-border hover:border-border-hover flex gap-3 rounded-lg
                    border p-2 transition-colors"
            >
                <WatchTracklistThumb
                    :scene="other.scene"
                    :at="other.passages[0]?.scene_start ?? 0"
                />
                <div class="min-w-0 flex-1 space-y-1">
                    <NuxtLink
                        :to="sceneAtLink(other.scene.id, other.passages[0]?.scene_start ?? 0)"
                        class="hover:text-lava block truncate font-medium text-white
                            transition-colors"
                        :title="other.scene.title"
                    >
                        {{ other.scene.title }}
                    </NuxtLink>
                    <p v-if="showRelation" class="text-dim">{{ sharedRelationText(other) }}</p>
                    <ul class="space-y-0.5">
                        <li v-for="p in passages(other)" :key="p.segment_ids[0]" class="text-dim">
                            at
                            <NuxtLink
                                :to="sceneAtLink(other.scene.id, p.scene_start)"
                                class="hover:text-lava font-mono text-white/80 transition-colors"
                                title="Open the other video there"
                                >{{ formatMarkerTime(p.scene_start) }}</NuxtLink
                            >,
                            <button
                                class="text-lava/80 hover:text-lava font-mono transition-colors"
                                title="Play this part here"
                                @click="emit('seek', p.start)"
                            >
                                {{ formatSegmentRange(p.start, p.end) }}
                            </button>
                            of this video
                            <span :title="matchTypeText(p.match_type)">
                                ({{ formatConfidence(p.confidence) }})
                            </span>
                        </li>
                    </ul>
                    <p v-if="other.passages.length > passages(other).length" class="text-dim">
                        and {{ other.passages.length - passages(other).length }} more
                    </p>
                    <p v-if="other.copies.length" class="text-dim truncate">
                        Copies:
                        <template v-for="(copy, i) in other.copies" :key="copy.id">
                            <span v-if="i">, </span>
                            <NuxtLink :to="`/watch/${copy.id}`" class="hover:text-lava">
                                {{ copy.title }}
                            </NuxtLink>
                        </template>
                    </p>
                </div>
                <button
                    v-if="canHide"
                    class="text-dim hover:text-lava self-start p-1 transition-colors"
                    title="Wrong match: hide it for everyone"
                    aria-label="Hide this match"
                    @click="emit('hide', otherSegmentIds(other))"
                >
                    <Icon name="heroicons:eye-slash" size="14" />
                </button>
            </li>
        </ul>
        <button
            v-if="hasMore"
            class="text-dim mt-2 transition-colors hover:text-white"
            :aria-expanded="all"
            @click="all = !all"
        >
            {{ all ? 'Show less' : `Show everything (${others.length.toLocaleString()})` }}
        </button>
    </section>
</template>
