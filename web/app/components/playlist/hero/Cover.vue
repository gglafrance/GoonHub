<script setup lang="ts">
// Cover of the playlist page hero: a mosaic of the first four thumbnails (one big thumbnail
// when there are fewer), with the item count. A click plays the playlist.
const props = defineProps<{
    thumbnails: string[];
    count: number;
    noun: string;
    icon: string;
}>();

const emit = defineEmits<{ play: [] }>();

const mosaic = computed(() => props.thumbnails.length >= 4);
</script>

<template>
    <button
        type="button"
        class="group border-border bg-void focus-visible:ring-lava/60 relative block aspect-video
            w-full overflow-hidden rounded-xl border shadow-2xl shadow-black/40 focus-visible:ring-2
            focus-visible:outline-none"
        :disabled="count === 0"
        :aria-label="count > 0 ? 'Play the playlist' : 'Empty playlist'"
        @click="emit('play')"
    >
        <div v-if="mosaic" class="grid h-full w-full grid-cols-2 grid-rows-2 gap-px">
            <img
                v-for="(src, i) in thumbnails.slice(0, 4)"
                :key="i"
                :src="src"
                alt=""
                class="h-full w-full object-cover"
                loading="lazy"
            />
        </div>
        <img
            v-else-if="thumbnails[0]"
            :src="thumbnails[0]"
            alt=""
            class="h-full w-full object-cover"
        />
        <div v-else class="flex h-full w-full items-center justify-center">
            <Icon :name="icon" size="36" class="text-dim" />
        </div>

        <!-- Play overlay -->
        <div
            v-if="count > 0"
            class="bg-void/0 group-hover:bg-void/40 absolute inset-0 flex items-center
                justify-center transition-colors motion-reduce:transition-none"
        >
            <span
                class="bg-lava flex h-12 w-12 items-center justify-center rounded-full text-white
                    opacity-0 shadow-lg transition-opacity group-hover:opacity-100
                    group-focus-visible:opacity-100 motion-reduce:transition-none"
            >
                <Icon name="heroicons:play-solid" size="22" />
            </span>
        </div>

        <!-- Count -->
        <span
            class="bg-void/85 absolute right-2 bottom-2 flex items-center gap-1 rounded-md px-2 py-1
                font-mono text-[11px] text-white backdrop-blur-sm"
        >
            <Icon :name="icon" size="12" />
            {{ count }} {{ noun }}
        </span>
    </button>
</template>
