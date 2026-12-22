<script setup lang="ts">
import type { FailingScene } from '~/types/jobs';
import { errorPreview, isErrorTruncated, toggleId, togglePage } from '~/utils/failingScenes';

const props = defineProps<{
    items: FailingScene[];
    actionLoading: string | null;
}>();

const emit = defineEmits<{
    retry: [id: number];
    clear: [id: number];
}>();

const selected = defineModel<number[]>('selected', { required: true });

const { formatSize } = useFormatter();
const { phaseLabel, phaseIcon } = useJobFormatting();

// Rows whose full error is shown
const expanded = ref<number[]>([]);

const pageIds = computed(() => props.items.map((i) => i.id));
const pageSelected = computed(
    () => pageIds.value.length > 0 && pageIds.value.every((id) => selected.value.includes(id)),
);
</script>

<template>
    <div class="divide-border divide-y text-[13px]">
        <label class="text-dim flex cursor-pointer items-center gap-3 px-4 py-2.5 sm:px-5">
            <input
                type="checkbox"
                class="accent-lava block h-4 w-4 cursor-pointer"
                :checked="pageSelected"
                @change="selected = togglePage(selected, pageIds)"
            />
            Select the page
        </label>
        <div
            v-for="item in props.items"
            :key="item.id"
            class="flex flex-wrap items-start gap-x-3 gap-y-3 px-4 py-3.5 sm:flex-nowrap sm:px-5"
        >
            <input
                type="checkbox"
                class="accent-lava mt-0.5 block h-4 w-4 shrink-0 cursor-pointer"
                :aria-label="`Select ${item.scene_title || `scene ${item.scene_id}`}`"
                :checked="selected.includes(item.id)"
                @change="selected = toggleId(selected, item.id)"
            />
            <div class="min-w-0 flex-1">
                <NuxtLink
                    :to="`/watch/${item.scene_id}`"
                    class="block truncate text-sm text-white underline-offset-2 hover:underline"
                    :title="item.scene_title"
                >
                    {{ item.scene_title || `Scene #${item.scene_id}` }}
                </NuxtLink>
                <div class="text-dim mt-0.5 flex flex-wrap gap-x-4 gap-y-0.5 tabular-nums">
                    <span class="flex items-center gap-1.5 text-white/80">
                        <Icon :name="phaseIcon(item.phase)" size="15" />
                        {{ phaseLabel(item.phase) }}
                    </span>
                    <span>Failed {{ item.failures }} times</span>
                    <span>Last <UiFormattedDate :datetime="item.last_failed_at" time /></span>
                    <span v-if="item.file_size != null">{{ formatSize(item.file_size) }}</span>
                </div>
                <div class="text-dim mt-1 truncate font-mono text-xs" :title="item.stored_path">
                    {{ item.stored_path }}
                </div>
                <code class="text-lava mt-1.5 block text-xs break-words whitespace-pre-wrap">{{
                    expanded.includes(item.id)
                        ? item.last_error
                        : errorPreview(item.last_error) || 'No error details'
                }}</code>
                <button
                    v-if="isErrorTruncated(item.last_error)"
                    type="button"
                    class="text-dim mt-0.5 underline underline-offset-2 hover:text-white"
                    @click="expanded = toggleId(expanded, item.id)"
                >
                    {{ expanded.includes(item.id) ? 'Less' : 'Full error' }}
                </button>
            </div>
            <div class="flex shrink-0 gap-1.5 max-sm:w-full max-sm:pl-7">
                <button
                    type="button"
                    :disabled="props.actionLoading !== null"
                    class="settings-button h-8 px-2.5"
                    title="Forget the failures and queue the job"
                    @click="emit('retry', item.id)"
                >
                    {{ props.actionLoading === `retry-${item.id}` ? '…' : 'Retry' }}
                </button>
                <button
                    type="button"
                    :disabled="props.actionLoading !== null"
                    class="settings-button h-8 border-transparent px-2.5"
                    title="Forget the failures without queuing anything"
                    @click="emit('clear', item.id)"
                >
                    {{ props.actionLoading === `clear-${item.id}` ? '…' : 'Clear' }}
                </button>
            </div>
        </div>
    </div>
</template>
