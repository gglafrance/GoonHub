<script setup lang="ts">
// Results of a live search of one tracker: its error (a signed out session points to the
// settings), the rows and "Load more" with the tracker's next cursor.
import type { TrackerLiveSection, TrackerTorrent } from '~/types/trackerIndex';

const props = defineProps<{
    section: TrackerLiveSection;
    name?: string;
    loadingMore: boolean;
    selectedKey?: string;
}>();
const emit = defineEmits<{ more: []; open: [t: TrackerTorrent]; tag: [tag: string] }>();

const perms = useMyPermissions();
const items = computed(() => props.section.items ?? []);
const errorText = computed(() =>
    props.section.error || props.section.code
        ? trackerErrorText(props.section.code, props.section.error)
        : '',
);
const signedOut = computed(() => props.section.code === 'signed_out');
</script>

<template>
    <section class="glass-panel min-w-0">
        <header class="border-border flex items-center justify-between gap-2 border-b px-3 py-2">
            <h2 class="flex items-center gap-1.5 text-xs font-semibold text-white">
                <Icon name="heroicons:signal" size="13" class="text-lava" />
                {{ name || section.tracker }}
                <span class="text-dim font-normal">
                    live · {{ items.length }} shown
                    <template v-if="section.total > 0">of {{ section.total }}</template>
                    <template v-if="section.filtered > 0">
                        · {{ section.filtered }} hidden by the filters
                    </template>
                </span>
            </h2>
        </header>
        <div
            v-if="errorText"
            class="border-lava/20 bg-lava/5 text-lava m-3 rounded-lg border px-3 py-2 text-xs"
        >
            {{ errorText }}
            <NuxtLink
                v-if="signedOut && perms.has('torrents:indexer_manage')"
                to="/settings?tab=torrents&subtab=trackers"
                class="ml-1 underline"
            >
                Open the settings
            </NuxtLink>
        </div>
        <p v-if="!errorText && items.length === 0" class="text-dim px-3 py-8 text-center text-xs">
            The tracker found nothing for this search.
        </p>
        <ul v-if="items.length" class="divide-border/50 divide-y">
            <TorrentsIndexerRow
                v-for="t in items"
                :key="t.key"
                :torrent="t"
                :selected="t.key === selectedKey"
                @open="emit('open', $event)"
                @tag="emit('tag', $event)"
            />
        </ul>
        <div v-if="section.next" class="border-border flex justify-center border-t px-3 py-2">
            <button
                type="button"
                class="border-border text-muted rounded-md border px-3 py-1 text-xs hover:text-white
                    disabled:opacity-40"
                :disabled="loadingMore"
                @click="emit('more')"
            >
                {{ loadingMore ? 'Loading...' : 'Load more' }}
            </button>
        </div>
    </section>
</template>
