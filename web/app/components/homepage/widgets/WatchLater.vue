<script setup lang="ts">
import type { HomepageSection, HomepageSectionData } from '~/types/homepage';

// watch_later widget (docs/WATCH_LATER.md): the next scenes of the user's queue, Play all, and
// a link to the queue page. Reloaded when the queue changes (any tab or device).
interface WatchLaterWidgetPayload {
    total: number;
    markers: number;
    first: { pos: number; scene_id: number; start: number | null } | null;
    forbidden?: boolean;
}

const props = defineProps<{
    section: HomepageSection;
    data: HomepageSectionData<WatchLaterWidgetPayload>;
}>();

const emit = defineEmits<{
    refresh: [];
}>();

const router = useRouter();
const watchLater = useWatchLaterStore();

const payload = computed(() => props.data.widget ?? null);
const total = computed(() => payload.value?.total ?? 0);

const playAll = () => {
    const first = payload.value?.first;
    if (!first) return;
    router.push({
        path: `/watch/${first.scene_id}`,
        query: watchLaterItemQuery({ start: first.start }, first.pos),
    });
};

// The queue changed elsewhere (added from a card, watched, reordered): reload the section
let timer: ReturnType<typeof setTimeout> | null = null;
watch(
    () => watchLater.version,
    () => {
        if (timer) clearTimeout(timer);
        timer = setTimeout(() => emit('refresh'), 600);
    },
);
onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
});
</script>

<template>
    <div>
        <HomepageWidgetsScenesEmpty
            v-if="payload?.forbidden"
            icon="heroicons:lock-closed"
            message="Watch later is not available for your account."
        />
        <template v-else>
            <HomepageWidgetsScenesToolbar
                :action-label="total > 0 ? 'Play all' : undefined"
                action-icon="heroicons:play"
                @action="playAll"
            >
                <NuxtLink :to="WATCH_LATER_PATH" class="hover:text-lava font-medium text-white">
                    {{ total }} in your queue
                </NuxtLink>
                <template v-if="payload && payload.markers > 0">
                    &middot; {{ payload.markers }} marker{{ payload.markers === 1 ? '' : 's' }}
                </template>
            </HomepageWidgetsScenesToolbar>
            <HomepageWidgetsScenesEmpty
                v-if="data.scenes.length === 0"
                :icon="WATCH_LATER_ICON"
                message="Nothing queued: use the clock on a scene card, or W on the watch page."
            />
            <HomepageSectionGrid
                v-else
                :scenes="data.scenes"
                :watch-progress="data.watch_progress"
                :ratings="data.ratings"
            />
        </template>
    </div>
</template>
