<script setup lang="ts">
import type { HomepageSection, HomepageSectionData } from '~/types/homepage';

// library_map widget (docs/LIBRARY_MAP.md): how much of the library was explored and one large
// zone still in the dark (another one each day), to send an expedition to.
interface LibraryMapWidgetPayload {
    scenes: number;
    watched: number;
    zone: { ref: string; name: string; scenes: number; watched: number } | null;
    forbidden?: boolean;
    disabled?: boolean;
}

const props = defineProps<{
    section: HomepageSection;
    data: HomepageSectionData<LibraryMapWidgetPayload>;
}>();

const emit = defineEmits<{
    refresh: [];
}>();

const store = useLibraryMapStore();
const settingsStore = useSettingsStore();
const { start } = useExpedition();

const payload = computed(() => props.data.widget ?? null);
const zone = computed(() => payload.value?.zone ?? null);
const zoneKnown = computed(
    () => settingsStore.libraryMapShowNames || (zone.value?.watched ?? 0) > 0,
);
const zoneLink = computed(() =>
    zone.value
        ? {
              path: LIBRARY_MAP_PATH,
              query: mapQuery({ ...defaultMapState(), by: 'actors', path: [zone.value.ref] }),
          }
        : LIBRARY_MAP_PATH,
);

const starting = ref(false);
const error = ref('');
const explore = async () => {
    if (starting.value || !zone.value) return;
    starting.value = true;
    error.value = '';
    try {
        await start({
            path: [zone.value.ref],
            place: zone.value.name,
            count: store.status?.expedition_default ?? 5,
        });
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The expedition could not start';
    } finally {
        starting.value = false;
    }
};

let timer: ReturnType<typeof setTimeout> | null = null;
watch(
    () => store.version,
    () => {
        if (timer) clearTimeout(timer);
        timer = setTimeout(() => emit('refresh'), 5000);
    },
);
onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
});
</script>

<template>
    <HomepageWidgetsScenesEmpty
        v-if="!payload || payload.forbidden || payload.disabled"
        icon="heroicons:map"
        :message="
            payload?.disabled
                ? 'The library map is turned off on this server.'
                : 'The library map is not available for your account.'
        "
    />
    <div v-else class="grid gap-3 md:grid-cols-2">
        <NuxtLink
            :to="LIBRARY_MAP_PATH"
            class="border-border bg-surface hover:border-border-hover block rounded-xl border p-4"
        >
            <span class="text-dim text-xs">Explored so far</span>
            <span class="mt-1 block font-mono text-2xl font-semibold text-white">
                {{ formatShare(payload.watched, payload.scenes) }}
            </span>
            <LibraryMapBar
                class="mt-2"
                :share="payload.scenes ? payload.watched / payload.scenes : 0"
            />
            <span class="text-dim mt-2 block text-xs">
                {{ formatMapCount(payload.watched) }} of {{ scenesText(payload.scenes) }}
            </span>
        </NuxtLink>
        <div class="border-border library-map-dark flex flex-col rounded-xl border p-4">
            <template v-if="zone">
                <span class="text-dim text-xs">Still in the dark</span>
                <NuxtLink
                    :to="zoneLink"
                    class="hover:text-lava mt-1 truncate text-base font-semibold"
                    :class="zoneKnown ? 'text-white' : 'text-muted tracking-widest'"
                    :aria-label="zoneKnown ? undefined : 'Unexplored zone'"
                >
                    {{ zoneKnown ? zone.name : UNKNOWN_NAME }}
                </NuxtLink>
                <span class="text-dim mt-1 text-xs">
                    {{ formatShare(zone.watched, zone.scenes) }} of {{ scenesText(zone.scenes) }}
                </span>
                <button
                    v-if="store.canExpedition"
                    type="button"
                    class="border-lava/40 text-lava hover:bg-lava/10 mt-auto flex h-8 items-center
                        gap-1.5 self-start rounded-lg border px-3 text-xs font-medium
                        disabled:opacity-50"
                    :disabled="starting"
                    @click="explore"
                >
                    <Icon name="heroicons:rocket-launch" size="13" />
                    Send an expedition
                </button>
                <span v-if="error" class="text-lava mt-1 text-[11px]" role="alert">{{
                    error
                }}</span>
            </template>
            <p v-else class="text-dim m-auto text-xs">No large zone left in the dark.</p>
        </div>
    </div>
</template>
