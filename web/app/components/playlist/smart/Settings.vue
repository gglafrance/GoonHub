<script setup lang="ts">
import type { PlaylistVisibility } from '~/types/playlist';

// Name, description and visibility of a new smart playlist, and the limit of any one.
defineProps<{ isNew: boolean; maxItems: number }>();
const name = defineModel<string>('name', { required: true });
const description = defineModel<string>('description', { required: true });
const visibility = defineModel<PlaylistVisibility>('visibility', { required: true });
const limit = defineModel<string | number>('limit', { required: true });
</script>

<template>
    <div class="glass-panel border-border grid gap-4 border p-4 md:grid-cols-2">
        <template v-if="isNew">
            <div>
                <label
                    class="text-dim mb-1.5 block text-[11px] font-medium tracking-wider uppercase"
                >
                    Name *
                </label>
                <input
                    v-model="name"
                    type="text"
                    maxlength="255"
                    placeholder="Unwatched favorites, Random 4K..."
                    class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20 w-full
                        rounded-lg border px-3 py-2 text-sm text-white placeholder-white/30
                        transition-all focus:ring-1 focus:outline-none"
                />
            </div>
            <div>
                <label
                    class="text-dim mb-1.5 block text-[11px] font-medium tracking-wider uppercase"
                >
                    Description
                </label>
                <input
                    v-model="description"
                    type="text"
                    maxlength="1000"
                    placeholder="Optional"
                    class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20 w-full
                        rounded-lg border px-3 py-2 text-sm text-white placeholder-white/30
                        transition-all focus:ring-1 focus:outline-none"
                />
            </div>
            <div>
                <label
                    class="text-dim mb-1.5 block text-[11px] font-medium tracking-wider uppercase"
                >
                    Visibility
                </label>
                <PlaylistVisibilityPicker v-model="visibility" />
            </div>
        </template>
        <div>
            <label class="text-dim mb-1.5 block text-[11px] font-medium tracking-wider uppercase">
                Limit
            </label>
            <input
                v-model="limit"
                type="number"
                min="1"
                :max="maxItems"
                :placeholder="`All matches, up to ${maxItems}`"
                class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20 w-full
                    rounded-lg border px-3 py-2 text-sm text-white placeholder-white/30
                    transition-all focus:ring-1 focus:outline-none"
            />
            <p class="text-dim mt-1.5 text-[10px]">
                Up to {{ maxItems.toLocaleString('en-US') }} videos on this server (set by an
                administrator). The playlist updates itself: new videos that match join it, the sort
                decides the order. Random keeps the same order until you reshuffle.
            </p>
        </div>
    </div>
</template>
