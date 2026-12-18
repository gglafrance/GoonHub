<script setup lang="ts">
import type { PlaylistVisibility } from '~/types/playlist';

// Who sees the playlist (docs/PLAYLISTS.md): the audiences the user's permissions allow
// (playlists:share for friends/mutuals/followers, playlists:publish for everyone), plus the
// current value so that a playlist published before can stay as it is.
const props = defineProps<{ current?: string }>();
const model = defineModel<PlaylistVisibility>({ required: true });

const perms = useMyPermissions();
const options = computed(() => selectablePlaylistVisibilities(perms.has, props.current));
const selected = computed(() => playlistVisibilityOption(model.value));
</script>

<template>
    <div>
        <div class="bg-surface flex flex-wrap gap-0.5 rounded-lg p-0.5">
            <button
                v-for="opt in options"
                :key="opt.value"
                type="button"
                class="flex min-w-[4.5rem] flex-1 items-center justify-center gap-1.5 rounded-md
                    py-1.5 text-[11px] font-medium transition-all"
                :class="
                    model === opt.value
                        ? 'bg-lava/15 text-lava shadow-sm'
                        : 'text-dim hover:text-white'
                "
                :title="opt.description"
                @click="model = opt.value"
            >
                <Icon :name="opt.icon" size="12" />
                {{ opt.label }}
            </button>
        </div>
        <p class="text-dim mt-1.5 text-[10px]">{{ selected.description }}</p>
    </div>
</template>
