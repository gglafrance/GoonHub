<script setup lang="ts">
import type { FastSortOption } from '~/utils/copyFastSort';
import type { StoragePath } from '~/types/storage';

// One file of the scene in the fast sort: click to keep it. preview tells what happens to this
// file when the hovered (or suggested) one is kept.
const props = defineProps<{
    option: FastSortOption;
    index: number;
    storagePaths: ReadonlyMap<number, StoragePath>;
    preview: 'keep' | 'delete' | 'forget' | 'stays' | null;
    suggested: boolean;
}>();

const emit = defineEmits<{
    keep: [];
    hover: [on: boolean];
}>();

const { formatSize } = useFormatter();

const storagePath = computed(() =>
    props.option.storagePathId ? props.storagePaths.get(props.option.storagePathId) : undefined,
);
const spName = computed(() =>
    props.option.storagePathId
        ? (storagePath.value?.name ?? `#${props.option.storagePathId}`)
        : '-',
);

const previewLabel = computed(() => {
    switch (props.preview) {
        case 'keep':
            return 'Kept';
        case 'delete':
            return 'Deleted from disk';
        case 'forget':
            return 'Forgotten (file stays)';
        case 'stays':
            return 'Stays (read-only storage)';
        default:
            return '';
    }
});
</script>

<template>
    <button
        type="button"
        class="group flex w-full items-start gap-3 rounded-lg border px-3 py-2.5 text-left
            transition-colors disabled:cursor-not-allowed disabled:opacity-40"
        :class="[
            preview === 'keep'
                ? 'border-emerald-500/60 bg-emerald-500/10'
                : preview === 'delete'
                  ? 'border-lava/30 bg-lava/5'
                  : 'border-border bg-white/2 hover:border-white/25',
            suggested && preview !== 'keep' ? 'ring-1 ring-emerald-500/30' : '',
        ]"
        :disabled="!!option.disabledReason"
        :title="option.disabledReason ?? 'Keep this file'"
        @click="emit('keep')"
        @mouseenter="emit('hover', true)"
        @mouseleave="emit('hover', false)"
        @focus="emit('hover', true)"
        @blur="emit('hover', false)"
    >
        <kbd
            class="border-border text-dim mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center
                rounded border bg-black/30 font-mono text-[10px]"
            >{{ index + 1 }}</kbd
        >
        <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
                <span
                    class="text-sm font-medium break-all"
                    :class="preview === 'delete' ? 'text-white/50 line-through' : 'text-white'"
                    >{{ fileName(option.path) }}</span
                >
                <span
                    v-if="option.isMain"
                    class="rounded border border-white/15 bg-white/5 px-1 text-[9px] text-white/70"
                    >Main file</span
                >
                <span
                    v-if="suggested"
                    class="rounded border border-emerald-500/30 bg-emerald-500/10 px-1 text-[9px]
                        text-emerald-400"
                    >Enter</span
                >
            </div>
            <p class="text-dim/70 mt-0.5 font-mono text-[10px] break-all">
                {{ dirName(option.path) || option.path }}
            </p>
            <p class="text-dim/50 flex flex-wrap items-center gap-x-2 font-mono text-[10px]">
                <span>{{ formatSize(option.size) }}</span>
                <span>
                    {{ spName }}
                    <span v-if="storagePath?.read_only" class="text-amber-400/80">(read-only)</span>
                </span>
                <span v-if="option.notSeenInLastScan" class="text-amber-400/80"
                    >not seen in the last scan</span
                >
                <span v-if="option.disabledReason" class="text-lava">{{
                    option.disabledReason
                }}</span>
            </p>
        </div>
        <span
            v-if="preview"
            class="shrink-0 self-center text-[10px] font-medium"
            :class="
                preview === 'keep'
                    ? 'text-emerald-400'
                    : preview === 'delete'
                      ? 'text-lava'
                      : 'text-dim'
            "
            >{{ previewLabel }}</span
        >
    </button>
</template>
