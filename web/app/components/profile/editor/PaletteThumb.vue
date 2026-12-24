<script setup lang="ts">
// A small schematic of what a block type looks like (the palette): video cards, markers,
// figures, a chart, a calendar, avatars...
const props = defineProps<{ type: string }>();

const SHAPES: Record<string, string> = {
    favorite_scenes: 'cards',
    recent_watches: 'cards',
    most_watched: 'cards',
    liked_scenes: 'cards',
    custom_list: 'cards',
    favorite_markers: 'markers',
    recent_markers: 'markers',
    stats: 'stats',
    ratings: 'bars',
    jizz: 'rows',
    activity_calendar: 'calendar',
    playlists: 'stack',
    exploration: 'stats',
    tier_lists: 'rows',
    friends: 'avatars',
};
const shape = computed(() => SHAPES[props.type] ?? 'cards');
const BARS = [2, 3, 5, 4, 7, 9, 6, 8, 4, 3];
const HEAT = [0, 2, 1, 3, 0, 1, 2, 3, 1, 0, 2, 1, 0, 3, 2, 1, 1, 0, 2, 3, 1];
const heat = (v: number) => ['bg-white/10', 'bg-lava/30', 'bg-lava/55', 'bg-lava/85'][v];
</script>

<template>
    <div
        class="border-border flex h-12 w-20 shrink-0 items-center justify-center overflow-hidden
            rounded-md border bg-black/40 p-1.5"
        aria-hidden="true"
    >
        <div v-if="shape === 'cards'" class="grid w-full grid-cols-2 gap-1">
            <div v-for="i in 4" :key="i" class="aspect-video rounded-[2px] bg-white/20" />
        </div>
        <div v-else-if="shape === 'markers'" class="grid w-full grid-cols-2 gap-1">
            <div v-for="i in 4" :key="i" class="relative aspect-video rounded-[2px] bg-white/15">
                <div class="bg-lava/80 absolute bottom-0 left-0 h-[2px] w-2/3" />
            </div>
        </div>
        <div v-else-if="shape === 'stats'" class="w-full space-y-1">
            <div class="grid grid-cols-3 gap-1">
                <div v-for="i in 3" :key="i" class="h-2.5 rounded-[2px] bg-white/20" />
            </div>
            <div class="bg-lava/60 h-1 w-4/5 rounded-full" />
            <div class="h-1 w-3/5 rounded-full bg-white/20" />
            <div class="h-1 w-2/5 rounded-full bg-white/15" />
        </div>
        <div v-else-if="shape === 'bars'" class="flex h-full w-full items-end gap-[2px]">
            <div
                v-for="(h, i) in BARS"
                :key="i"
                class="flex-1 rounded-t-[1px]"
                :class="i === 5 ? 'bg-lava/80' : 'bg-white/25'"
                :style="{ height: `${h * 10}%` }"
            />
        </div>
        <div v-else-if="shape === 'rows'" class="w-full space-y-1">
            <div v-for="i in 3" :key="i" class="flex items-center gap-1">
                <div class="aspect-video w-5 rounded-[2px] bg-white/20" />
                <div class="h-1 flex-1 rounded-full bg-white/15" />
                <div class="bg-lava/70 h-1.5 w-2 rounded-full" />
            </div>
        </div>
        <div v-else-if="shape === 'calendar'" class="grid w-full grid-cols-7 gap-[2px]">
            <div
                v-for="(v, i) in HEAT"
                :key="i"
                class="aspect-square rounded-[1px]"
                :class="heat(v)"
            />
        </div>
        <div v-else-if="shape === 'stack'" class="flex w-full gap-1">
            <div v-for="i in 3" :key="i" class="flex-1 space-y-0.5">
                <div class="aspect-square rounded-[2px] bg-white/20" />
                <div class="h-0.5 w-3/4 rounded-full bg-white/20" />
            </div>
        </div>
        <div v-else class="flex w-full items-center justify-center gap-1">
            <div
                v-for="i in 4"
                :key="i"
                class="h-4 w-4 rounded-full border border-white/20"
                :class="i === 1 ? 'bg-lava/50' : 'bg-white/15'"
            />
        </div>
    </div>
</template>
