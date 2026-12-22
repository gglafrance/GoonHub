<script setup lang="ts">
import type { SwipeSourceKind } from '~/types/swipe';

// Where the cards come from; a saved search or a playlist is then chosen in a list.
const kind = defineModel<SwipeSourceKind>('kind', { required: true });
const searchUuid = defineModel<string>('searchUuid', { required: true });
const playlistUuid = defineModel<string>('playlistUuid', { required: true });

const { fetchSavedSearches } = useApiSavedSearches();
const { fetchPlaylists } = useApiPlaylists();

const options = ref<{ value: string; label: string }[]>([]);
const loading = ref(false);
const error = ref('');
let seq = 0;

watch(
    kind,
    async (k) => {
        const mine = ++seq;
        options.value = [];
        error.value = '';
        if (k !== 'search' && k !== 'playlist') return;
        loading.value = true;
        try {
            const list =
                k === 'search'
                    ? ((await fetchSavedSearches()).data ?? []).map((s) => ({
                          value: s.uuid,
                          label: s.name,
                      }))
                    : ((await fetchPlaylists({ limit: 100 })).data ?? [])
                          .filter((p) => p.kind !== 'markers')
                          .map((p) => ({ value: p.uuid, label: p.name }));
            if (mine !== seq) return;
            options.value = list;
            const first = list[0]?.value ?? '';
            if (k === 'search') searchUuid.value ||= first;
            else playlistUuid.value ||= first;
        } catch (e: unknown) {
            if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load';
        } finally {
            if (mine === seq) loading.value = false;
        }
    },
    { immediate: true },
);
</script>

<template>
    <div class="space-y-3">
        <div class="grid gap-2 sm:grid-cols-2" role="radiogroup" aria-label="Videos">
            <button
                v-for="s in SWIPE_SOURCES"
                :key="s.value"
                type="button"
                role="radio"
                :aria-checked="kind === s.value"
                class="flex items-start gap-2.5 rounded-lg border px-3 py-2.5 text-left
                    transition-colors"
                :class="
                    kind === s.value
                        ? 'border-lava/50 bg-lava/10'
                        : 'border-border hover:border-white/20'
                "
                @click="kind = s.value"
            >
                <Icon
                    :name="s.icon"
                    size="16"
                    class="mt-0.5 shrink-0"
                    :class="kind === s.value ? 'text-lava' : 'text-dim'"
                />
                <span class="min-w-0">
                    <span class="block text-xs font-medium text-white">{{ s.label }}</span>
                    <span class="text-dim block text-[11px]">{{ s.hint }}</span>
                </span>
            </button>
        </div>
        <template v-if="kind === 'search' || kind === 'playlist'">
            <LoadingSpinner v-if="loading" />
            <p v-else-if="error" class="text-lava text-[11px]">{{ error }}</p>
            <p v-else-if="!options.length" class="text-dim text-[11px]">
                {{
                    kind === 'search'
                        ? 'You have no saved search: save one from the Search page.'
                        : 'You have no playlist of videos yet.'
                }}
            </p>
            <UiSelectMenu
                v-else-if="kind === 'search'"
                v-model="searchUuid"
                :options="options"
                aria-label="Saved search"
            />
            <UiSelectMenu v-else v-model="playlistUuid" :options="options" aria-label="Playlist" />
        </template>
    </div>
</template>
