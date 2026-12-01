<script setup lang="ts">
import type { CopyFastSortOthers, SceneCopyFilters } from '~/types/duplicates';
import type { StoragePath } from '~/types/storage';

// Fast sort of the copies: one scene at a time with all its files; a click (or 1-9, Enter for
// the suggested one) keeps that file and deletes or forgets all the others after an undo
// delay, and the next scene comes at once. The filters and sort of the Copies view apply.
const props = defineProps<{
    filters: SceneCopyFilters;
    storagePaths: StoragePath[];
}>();

const STORAGE_KEY = 'goonhub:copies-fast-sort';

const { formatSize } = useFormatter();
const filtersRef = computed(() => props.filters);
const fs = useCopyFastSort(filtersRef);

const others = ref<CopyFastSortOthers>('delete');
const preferredSp = ref<number | null>(null);
// Deleting needs a confirmation once per visit of the fast sort
const armed = ref(false);
const understood = ref(false);

onMounted(() => {
    try {
        const saved = JSON.parse(localStorage.getItem(STORAGE_KEY) || '{}');
        if (saved.others === 'delete' || saved.others === 'forget') others.value = saved.others;
        if (typeof saved.preferredSp === 'number') preferredSp.value = saved.preferredSp;
    } catch {
        // defaults
    }
});
watch([others, preferredSp], () => {
    localStorage.setItem(
        STORAGE_KEY,
        JSON.stringify({ others: others.value, preferredSp: preferredSp.value }),
    );
});

const ready = computed(() => others.value === 'forget' || armed.value);
const storagePathMap = computed(() => new Map(props.storagePaths.map((sp) => [sp.id, sp])));
const options = computed(() => (fs.current.value ? fastSortOptions(fs.current.value) : []));
const suggested = computed(() => suggestedOption(options.value, preferredSp.value));
const hovered = ref<number | null>(null);
watch(
    () => fs.current.value?.scene_id,
    () => (hovered.value = null),
);

// What happens to each file when the hovered one (else the suggested one) is kept
const previewOf = (i: number) => {
    const target = hovered.value ?? suggested.value;
    if (target < 0 || options.value[target]?.disabledReason) return null;
    if (i === target) return 'keep';
    if (others.value === 'forget') return 'forget';
    const sp = options.value[i]?.storagePathId;
    return sp && storagePathMap.value.get(sp)?.read_only ? 'stays' : 'delete';
};

const keepAt = (i: number) => {
    const opt = options.value[i];
    if (!ready.value || !opt || opt.disabledReason) return;
    fs.keep(opt, others.value);
};

const onKey = (e: KeyboardEvent) => {
    const t = e.target as HTMLElement | null;
    if (t && (t.isContentEditable || ['INPUT', 'SELECT', 'TEXTAREA'].includes(t.tagName))) return;
    if (e.altKey || e.metaKey) return;
    const key = e.key.toLowerCase();
    if (key === 'z' || (key === 'backspace' && !e.ctrlKey)) {
        e.preventDefault();
        fs.undo();
        return;
    }
    if (e.ctrlKey || !ready.value || !fs.current.value) return;
    const i = keyToOption(e.key, options.value.length);
    if (i !== null) {
        e.preventDefault();
        keepAt(i);
    } else if (key === 'enter' && suggested.value >= 0) {
        e.preventDefault();
        keepAt(suggested.value);
    } else if (key === 's' || key === 'arrowright') {
        e.preventDefault();
        fs.skip();
    }
};
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <div>
        <!-- Settings of the session -->
        <div class="mb-3 flex flex-wrap items-center gap-3 text-[11px]">
            <div class="border-border flex overflow-hidden rounded-md border">
                <button
                    v-for="o in ['delete', 'forget'] as const"
                    :key="o"
                    class="px-2.5 py-1 transition-colors"
                    :class="others === o ? 'bg-lava/15 text-white' : 'text-dim hover:text-white'"
                    @click="others = o"
                >
                    {{ o === 'delete' ? 'Delete the other files' : 'Forget the other copies' }}
                </button>
            </div>
            <label class="text-dim flex items-center gap-1.5">
                Suggest
                <select
                    :value="preferredSp ?? ''"
                    class="border-border bg-panel rounded-md border px-2 py-1 text-white"
                    @change="
                        preferredSp = ($event.target as HTMLSelectElement).value
                            ? Number(($event.target as HTMLSelectElement).value)
                            : null
                    "
                >
                    <option value="">the main file</option>
                    <option v-for="sp in storagePaths" :key="sp.id" :value="sp.id">
                        the file on {{ sp.name }}
                    </option>
                </select>
            </label>
            <span class="text-dim ml-auto font-mono">
                {{ fs.stats.value.scenes }} sorted · {{ formatSize(fs.stats.value.freed) }} freed ·
                {{ fs.queue.value.length }}{{ fs.exhausted.value ? '' : '+' }} to go
            </span>
        </div>

        <!-- Confirmation before deleting files -->
        <div v-if="!ready" class="border-lava/30 bg-lava/5 mb-3 rounded-lg border p-4 text-xs">
            <p class="mb-2 text-white">
                Each click keeps one file and deletes every other file of the scene from disk. A
                decision is sent {{ FAST_SORT_UNDO_MS / 1000 }} s later: until then, Undo (Z)
                cancels it. A deleted file cannot be recovered.
            </p>
            <p class="text-dim mb-3">
                The server reads each file again first: a file that no longer has the same content
                as the kept one, or on a read-only storage path, is kept. Files added by a scan
                since the scene was shown cancel the decision. The names of the deleted files are
                kept on the scene as alternative titles.
            </p>
            <label class="mb-3 flex items-center gap-2 text-white">
                <input v-model="understood" type="checkbox" class="accent-lava" />
                I understand that the other files are deleted from disk
            </label>
            <button
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 font-semibold text-white
                    transition-colors disabled:opacity-40"
                :disabled="!understood"
                @click="armed = true"
            >
                Start
            </button>
        </div>

        <DuplicatesCopiesFastPending
            :pending="fs.pending.value"
            :can-undo="fs.canUndo.value"
            @undo="fs.undo"
            @commit="fs.commit"
        />

        <!-- Current scene -->
        <div v-if="fs.current.value" class="border-border rounded-xl border bg-white/2 p-4">
            <div class="mb-3 flex items-start gap-3">
                <img
                    v-if="fs.current.value.thumbnail_path"
                    :src="`/thumbnails/${fs.current.value.scene_id}?size=sm`"
                    alt=""
                    class="h-16 w-28 shrink-0 rounded object-cover"
                />
                <div class="min-w-0 flex-1">
                    <NuxtLink
                        :to="`/watch/${fs.current.value.scene_id}`"
                        target="_blank"
                        class="hover:text-lava text-sm font-medium break-all text-white
                            transition-colors"
                    >
                        {{ fs.current.value.title || fileName(fs.current.value.stored_path) }}
                    </NuxtLink>
                    <p class="text-dim mt-0.5 font-mono text-[10px]">
                        {{ options.length }} files · {{ formatSize(fs.current.value.size) }} each
                        <span v-if="fs.current.value.is_trashed" class="text-amber-400">
                            · scene in trash</span
                        >
                    </p>
                </div>
                <button
                    class="border-border hover:bg-surface-hover flex shrink-0 items-center gap-1
                        rounded-md border px-2 py-1 text-[11px] text-white transition-colors"
                    title="Skip this scene (S or Right arrow)"
                    @click="fs.skip"
                >
                    Skip <kbd class="text-dim font-mono text-[9px]">S</kbd>
                </button>
            </div>
            <div class="space-y-1.5" :class="ready ? '' : 'pointer-events-none opacity-50'">
                <DuplicatesCopiesFastOption
                    v-for="(opt, i) in options"
                    :key="opt.copyId ?? 'main'"
                    :option="opt"
                    :index="i"
                    :storage-paths="storagePathMap"
                    :preview="ready ? previewOf(i) : null"
                    :suggested="i === suggested"
                    @keep="keepAt(i)"
                    @hover="(on: boolean) => (hovered = on ? i : null)"
                />
            </div>
            <p class="text-dim/60 mt-3 text-[10px]">
                1-{{ Math.min(9, options.length) }} keep · Enter keep the suggested file · S skip ·
                Z undo
            </p>
        </div>
        <div v-else-if="fs.loading.value" class="flex items-center justify-center py-20">
            <div
                class="border-lava/30 border-t-lava h-6 w-6 animate-spin rounded-full border-2"
            ></div>
        </div>
        <div v-else class="py-16 text-center">
            <Icon name="heroicons:check-circle" size="40" class="mx-auto mb-2 text-emerald-500" />
            <p class="text-dim text-sm">
                {{ fs.loadError.value || 'No more scenes with copies for these filters' }}
            </p>
            <button
                v-if="fs.loadError.value || !fs.exhausted.value"
                class="text-lava mt-2 text-xs hover:underline"
                @click="fs.refill"
            >
                Retry
            </button>
        </div>

        <!-- Session log -->
        <ul v-if="fs.log.value.length" class="mt-4 space-y-0.5">
            <li
                v-for="entry in fs.log.value"
                :key="entry.id"
                class="flex gap-2 font-mono text-[10px]"
                :class="entry.error ? 'text-amber-400/90' : 'text-dim'"
            >
                <NuxtLink
                    :to="`/watch/${entry.sceneId}`"
                    target="_blank"
                    class="max-w-64 shrink-0 truncate text-white/70 hover:text-white"
                    >{{ entry.title }}</NuxtLink
                >
                <span class="min-w-0 break-all">{{ entry.text }}</span>
            </li>
        </ul>
    </div>
</template>
