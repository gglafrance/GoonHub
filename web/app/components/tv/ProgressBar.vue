<script setup lang="ts">
// Position in the programme on the TV screen, with a mark at the live position. Clicking or
// dragging goes there: before the live position it is left, past it the programme is live again.
const props = defineProps<{
    time: number;
    duration: number;
    /** Live position, null when the programme shown is over */
    liveAt: number | null;
    /** How far back one may go */
    earliest: number;
}>();

const emit = defineEmits<{ seek: [target: number] }>();

const { formatDuration } = useFormatter();

const dragging = ref<number | null>(null);
const shown = computed(() => dragging.value ?? props.time);
const percent = (seconds: number) =>
    props.duration > 0 ? Math.min(100, Math.max(0, (seconds / props.duration) * 100)) : 0;

const onInput = (e: Event) => {
    const target = Number((e.target as HTMLInputElement).value);
    dragging.value = Math.max(props.earliest, Math.min(target, props.liveAt ?? target));
};
const onChange = (e: Event) => {
    emit('seek', Number((e.target as HTMLInputElement).value));
    dragging.value = null;
};
</script>

<template>
    <div class="flex items-center gap-2 text-[11px] text-white/80 tabular-nums" @click.stop>
        <span>{{ formatDuration(shown) }}</span>
        <div class="relative h-4 flex-1">
            <div class="absolute inset-x-0 top-1/2 h-1 -translate-y-1/2 rounded bg-white/20">
                <div
                    v-if="liveAt !== null"
                    class="absolute inset-y-0 left-0 rounded bg-white/30"
                    :style="{ width: `${percent(liveAt)}%` }"
                />
                <div
                    class="bg-lava absolute inset-y-0 left-0 rounded"
                    :style="{ width: `${percent(shown)}%` }"
                />
            </div>
            <input
                type="range"
                min="0"
                :max="duration"
                step="1"
                :value="shown"
                class="absolute inset-0 h-full w-full cursor-pointer opacity-0"
                aria-label="Position in the programme"
                @input="onInput"
                @change="onChange"
            />
        </div>
        <span>{{ formatDuration(duration) }}</span>
    </div>
</template>
