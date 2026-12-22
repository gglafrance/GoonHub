<script setup lang="ts">
// Actions on the video of a programme: like, O, watch later, open its page (at `at` seconds when
// it is being watched).
const props = defineProps<{
    sceneId: number;
    at?: number;
}>();

const sceneIdRef = computed(() => props.sceneId);
const { fetchSceneInteractions } = useApiScenes();
const { liked, toggle: toggleLike, setLiked } = useSceneLike(sceneIdRef);
const { count, increment, setCount } = useSceneJizzCount(sceneIdRef);

watch(
    sceneIdRef,
    async (id) => {
        setLiked(false);
        setCount(0);
        try {
            const res = (await fetchSceneInteractions(id)) as {
                liked?: boolean;
                jizzed_count?: number;
            };
            if (sceneIdRef.value !== id) return;
            setLiked(res.liked === true);
            setCount(res.jizzed_count ?? 0);
        } catch {
            // the buttons work without them
        }
    },
    { immediate: true },
);

const to = computed(() => ({
    path: `/watch/${props.sceneId}`,
    query: props.at && props.at > 5 ? { t: String(Math.floor(props.at)) } : {},
}));

const button =
    'border-border hover:border-border-hover inline-flex h-8 items-center gap-1.5 rounded-lg border px-2.5 text-xs font-medium transition-colors';
</script>

<template>
    <div class="flex flex-wrap items-center gap-2">
        <button
            type="button"
            :class="[button, liked ? 'text-lava' : 'text-white/80 hover:text-white']"
            :aria-pressed="liked"
            @click="toggleLike"
        >
            <Icon :name="liked ? 'heroicons:heart-solid' : 'heroicons:heart'" size="15" />
            {{ liked ? 'Liked' : 'Like' }}
        </button>
        <button
            type="button"
            :class="[button, count > 0 ? 'text-white' : 'text-white/80 hover:text-white']"
            title="Add an O"
            @click="increment"
        >
            <Icon name="fluent-emoji-high-contrast:sweat-droplets" size="15" />
            <span class="tabular-nums">{{ count > 0 ? count : 'O' }}</span>
        </button>
        <WatchLaterToggle :scene-id="sceneId" variant="bar" class="h-8!" />
        <NuxtLink :to="to" :class="button" class="text-white/80 hover:text-white">
            <Icon name="heroicons:arrow-top-right-on-square" size="15" />
            Open the video
        </NuxtLink>
    </div>
</template>
