<script setup lang="ts">
// Star rating of an item, by halves. A click on the current value takes it back.
const props = withDefaults(defineProps<{ value: number; size?: number }>(), { size: 20 });
const emit = defineEmits<{ rate: [stars: number] }>();

const hover = ref(0);
const shown = computed(() => hover.value || props.value);
const HALVES = [0.5, 1, 1.5, 2, 2.5, 3, 3.5, 4, 4.5, 5];
const fill = (star: number) => `${Math.min(1, Math.max(0, shown.value - star + 1)) * 100}%`;
</script>

<template>
    <div class="flex items-center gap-1.5" @pointerleave="hover = 0">
        <div
            class="relative flex"
            role="group"
            :aria-label="value ? `Your rating: ${value} of 5` : 'Not rated'"
        >
            <span v-for="star in 5" :key="star" class="relative" aria-hidden="true">
                <Icon name="heroicons:star" :size="size" class="text-white/25" />
                <span
                    class="absolute inset-y-0 left-0 overflow-hidden"
                    :style="{ width: fill(star) }"
                >
                    <Icon name="heroicons:star-solid" :size="size" class="text-lava max-w-none" />
                </span>
            </span>
            <span class="absolute inset-0 flex">
                <button
                    v-for="n in HALVES"
                    :key="n"
                    type="button"
                    class="focus-visible:ring-lava flex-1 cursor-pointer rounded outline-none
                        focus-visible:ring-1"
                    :aria-label="n === value ? 'Take the rating back' : `Rate ${n}`"
                    @pointerenter="$event.pointerType === 'mouse' && (hover = n)"
                    @click="emit('rate', n === value ? 0 : n)"
                />
            </span>
        </div>
        <span class="text-muted min-w-6 text-xs tabular-nums">{{ shown || '' }}</span>
    </div>
</template>
