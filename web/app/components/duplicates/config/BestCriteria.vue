<script setup lang="ts">
// Ordered criteria used to pick the best variant of a duplicate group (first difference wins).
const props = defineProps<{
    modelValue: string[] | undefined;
    available?: string[];
}>();

const emit = defineEmits<{
    'update:modelValue': [value: string[]];
}>();

const DEFAULT_CRITERIA = ['resolution', 'duration', 'bitrate', 'size_small'];
const ALL_CRITERIA = [
    'resolution',
    'duration',
    'bitrate',
    'size_small',
    'size_large',
    'frame_rate',
    'codec',
    'oldest',
    'newest',
];

const LABELS: Record<string, { label: string; desc: string }> = {
    resolution: { label: 'Resolution', desc: 'Highest resolution first' },
    duration: { label: 'Duration', desc: 'Longest first' },
    bitrate: { label: 'Bitrate', desc: 'Highest bitrate first' },
    size_small: { label: 'Smallest file', desc: 'Smallest file first' },
    size_large: { label: 'Largest file', desc: 'Largest file first' },
    frame_rate: { label: 'Frame rate', desc: 'Highest frame rate first' },
    codec: { label: 'Codec', desc: 'AV1 > HEVC > H.264 > other' },
    oldest: { label: 'Oldest', desc: 'Added to the library first' },
    newest: { label: 'Newest', desc: 'Added to the library last' },
};

// Pairs that cannot be used together
const EXCLUSIVE: Record<string, string> = {
    size_small: 'size_large',
    size_large: 'size_small',
    oldest: 'newest',
    newest: 'oldest',
};

const selected = computed(() => (props.modelValue?.length ? props.modelValue : DEFAULT_CRITERIA));

const unused = computed(() =>
    (props.available?.length ? props.available : ALL_CRITERIA).filter(
        (c) => !selected.value.includes(c) && !selected.value.includes(EXCLUSIVE[c] ?? ''),
    ),
);

const update = (value: string[]) => emit('update:modelValue', value);

const move = (index: number, offset: number) => {
    const next = [...selected.value];
    const target = index + offset;
    if (target < 0 || target >= next.length) return;
    [next[index], next[target]] = [next[target]!, next[index]!];
    update(next);
};

const remove = (index: number) => {
    if (selected.value.length <= 1) return;
    update(selected.value.filter((_, i) => i !== index));
};

const add = (criterion: string) => update([...selected.value, criterion]);

const reset = () => update([...DEFAULT_CRITERIA]);

const iconButton =
    'text-dim flex h-8 w-8 items-center justify-center rounded-md transition-colors ' +
    'hover:bg-white/8 hover:text-white disabled:pointer-events-none disabled:opacity-25';
</script>

<template>
    <SettingsSection
        title="Which copy to keep"
        description="Checked in this order: the first criterion that differs between two videos decides."
    >
        <template #actions>
            <button type="button" class="settings-button" @click="reset">Default order</button>
        </template>
        <ol class="divide-border divide-y">
            <li
                v-for="(criterion, index) in selected"
                :key="criterion"
                class="flex items-center gap-3 py-2.5 pr-2 pl-4 sm:pr-3 sm:pl-5"
            >
                <span class="text-dim w-4 text-[13px] tabular-nums">{{ index + 1 }}</span>
                <div class="min-w-0 flex-1">
                    <div class="text-sm font-medium text-white">
                        {{ LABELS[criterion]?.label ?? criterion }}
                    </div>
                    <div class="text-dim text-[13px]">{{ LABELS[criterion]?.desc }}</div>
                </div>
                <div class="flex">
                    <button
                        type="button"
                        :class="iconButton"
                        :disabled="index === 0"
                        title="Move up"
                        @click="move(index, -1)"
                    >
                        <Icon name="heroicons:chevron-up" size="16" />
                    </button>
                    <button
                        type="button"
                        :class="iconButton"
                        :disabled="index === selected.length - 1"
                        title="Move down"
                        @click="move(index, 1)"
                    >
                        <Icon name="heroicons:chevron-down" size="16" />
                    </button>
                    <button
                        type="button"
                        :class="iconButton"
                        :disabled="selected.length <= 1"
                        title="Remove"
                        @click="remove(index)"
                    >
                        <Icon name="heroicons:x-mark" size="16" />
                    </button>
                </div>
            </li>
        </ol>
        <div v-if="unused.length" class="flex flex-wrap gap-2 px-4 py-3.5 sm:px-5">
            <button
                v-for="criterion in unused"
                :key="criterion"
                type="button"
                class="settings-button h-8 px-2.5"
                :title="LABELS[criterion]?.desc"
                @click="add(criterion)"
            >
                <Icon name="heroicons:plus" size="14" />
                {{ LABELS[criterion]?.label ?? criterion }}
            </button>
        </div>
    </SettingsSection>
</template>
