<script setup lang="ts">
import type { SmartPlaylistPreview } from '~/types/playlist';

// Live preview of the rules being edited: how many videos the playlist would list for you and
// the first ones (resolved by the server like the playlist itself).
defineProps<{
    preview: SmartPlaylistPreview | null;
    loading: boolean;
    error: string;
    personal: boolean;
}>();
</script>

<template>
    <div>
        <div class="text-dim mb-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
            <span v-if="loading" class="flex items-center gap-1.5">
                <Icon name="heroicons:arrow-path" size="12" class="animate-spin" />
                Updating the preview...
            </span>
            <template v-else-if="preview && !preview.unavailable">
                <span>
                    <span class="font-mono text-white">{{ preview.count }}</span>
                    video{{ preview.count === 1 ? '' : 's' }} in the playlist
                </span>
                <span v-if="preview.total_matches > preview.count" class="opacity-70">
                    ({{ preview.total_matches }} match, cut by the limit)
                </span>
            </template>
            <span
                v-if="personal"
                class="flex items-center gap-1 rounded bg-white/5 px-1.5 py-0.5 text-[10px]"
                title="Watched, rated, liked, O and marker rules use the data of whoever plays it"
            >
                <Icon name="heroicons:user" size="10" />
                Personal rules: each viewer gets their own list
            </span>
        </div>

        <ErrorAlert v-if="error" :message="error" class="mb-3" />
        <p
            v-else-if="preview?.unavailable"
            class="border-border text-dim rounded-lg border border-dashed px-4 py-6 text-center
                text-xs"
        >
            {{ smartUnavailableMessage(preview.unavailable) }}
        </p>
        <p
            v-else-if="preview && preview.scenes.length === 0 && !loading"
            class="border-border text-dim rounded-lg border border-dashed px-4 py-10 text-center
                text-xs"
        >
            No video matches these rules yet. The playlist fills itself as videos match.
        </p>
        <div
            v-else-if="preview"
            class="grid grid-cols-2 gap-3 transition-opacity sm:grid-cols-3 xl:grid-cols-4"
            :class="loading ? 'opacity-50' : ''"
        >
            <SceneCard
                v-for="scene in preview.scenes"
                :key="scene.id"
                :scene="scene"
                fluid
                preview
            />
        </div>
    </div>
</template>
