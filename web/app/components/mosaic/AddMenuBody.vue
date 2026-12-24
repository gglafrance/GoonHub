<script setup lang="ts">
import type { MosaicAddChoice, MosaicMenuEntry } from '~/utils/mosaicCollections';

// Content of the "Add to mosaic" menu (MosaicAddMenu): what to add (when there are choices),
// the user's mosaics, "New mosaic" and "Open without saving".
const props = defineProps<{
    label: string;
    choices: MosaicAddChoice[];
    entries: MosaicMenuEntry[];
    /** uuid being added to, 'new' while creating */
    busy: string | null;
    draftTo: { path: string; query: Record<string, string> };
}>();

const choice = defineModel<number>('choice', { required: true });

const emit = defineEmits<{
    add: [uuid: string];
    create: [];
    close: [];
}>();

const store = useMosaicsStore();

const statusText = (entry: MosaicMenuEntry) => {
    if (entry.status === 'present') return 'Already in';
    if (entry.status === 'full') return 'Full';
    return '';
};
const entryTitle = (entry: MosaicMenuEntry) => {
    if (entry.status === 'present') return 'Already in this mosaic';
    if (entry.status === 'full') {
        return `This mosaic is full (${store.maxTiles} tiles): remove a tile first`;
    }
    return `Add to ${entry.name}`;
};
const loading = computed(() => store.canSave && !store.loaded);
const newTitle = computed(() =>
    store.atLimit
        ? `You have ${store.maxPerUser} mosaics: delete one first`
        : 'Create a mosaic with it',
);
// Many mosaics: type a part of the name
const query = ref('');
const searchable = computed(() => props.entries.length > 8);
const shown = computed(() => {
    const q = query.value.trim().toLowerCase();
    return q ? props.entries.filter((e) => e.name.toLowerCase().includes(q)) : props.entries;
});
const hasChoices = computed(() => props.choices.length > 1);
</script>

<template>
    <div class="flex items-center justify-between gap-2 px-3 pt-2.5 pb-1.5">
        <span class="text-[11px] font-semibold tracking-wide text-white/80 uppercase">
            {{ label }}
        </span>
        <button
            type="button"
            class="text-dim hover:text-white"
            aria-label="Close"
            @click="emit('close')"
        >
            <Icon name="heroicons:x-mark" size="14" />
        </button>
    </div>

    <!-- What to add: the whole video or the A-B loop -->
    <div v-if="hasChoices" class="flex gap-1 px-3 pb-2" role="radiogroup">
        <button
            v-for="(c, i) in choices"
            :key="i"
            type="button"
            role="radio"
            :aria-checked="choice === i"
            class="min-w-0 flex-1 truncate rounded-md border px-2 py-1 text-[11px] font-medium
                transition-colors"
            :class="
                choice === i
                    ? 'border-lava/50 bg-lava/15 text-white'
                    : 'border-border text-dim hover:text-white'
            "
            :title="c.label"
            @click="choice = i"
        >
            {{ c.label }}
        </button>
    </div>

    <div v-if="searchable" class="px-3 pb-2">
        <input
            v-model="query"
            type="search"
            placeholder="Find a mosaic"
            aria-label="Find a mosaic"
            class="border-border bg-void/60 w-full rounded-md border px-2 py-1 text-xs text-white
                placeholder-white/30 focus:border-white/20 focus:outline-none"
        />
    </div>

    <div class="border-border min-h-0 flex-1 overflow-y-auto border-t py-1">
        <div v-if="loading" class="text-dim flex items-center gap-2 px-3 py-2 text-xs">
            <Icon name="svg-spinners:ring-resize" size="13" />
            Loading your mosaics...
        </div>
        <template v-else-if="store.canSave">
            <div v-if="entries.length === 0" class="text-dim px-3 py-2 text-xs">
                No mosaic yet: create one below.
            </div>
            <div v-else-if="shown.length === 0" class="text-dim px-3 py-2 text-xs">
                No mosaic with this name.
            </div>
            <button
                v-for="entry in shown"
                :key="entry.uuid"
                type="button"
                class="hover:bg-surface-hover flex w-full items-center gap-2.5 px-3 py-2 text-left
                    transition-colors disabled:cursor-not-allowed disabled:opacity-45
                    disabled:hover:bg-transparent"
                :disabled="entry.status !== 'ok' || !!busy"
                :title="entryTitle(entry)"
                @click="emit('add', entry.uuid)"
            >
                <Icon
                    :name="
                        busy === entry.uuid
                            ? 'svg-spinners:ring-resize'
                            : entry.status === 'present'
                              ? 'heroicons:check'
                              : 'heroicons:squares-2x2'
                    "
                    size="14"
                    :class="entry.status === 'present' ? 'text-emerald-400' : 'text-lava'"
                    class="shrink-0"
                />
                <span class="min-w-0 flex-1 truncate text-xs text-white">{{ entry.name }}</span>
                <span v-if="statusText(entry)" class="text-dim shrink-0 text-[10px]">
                    {{ statusText(entry) }}
                </span>
                <span
                    class="shrink-0 font-mono text-[10px]"
                    :class="entry.count >= store.maxTiles ? 'text-lava' : 'text-dim'"
                >
                    {{ entry.count }}/{{ store.maxTiles }}
                </span>
            </button>
        </template>
    </div>

    <div class="border-border border-t py-1">
        <button
            v-if="store.canSave"
            type="button"
            class="hover:bg-surface-hover flex w-full items-center gap-2.5 px-3 py-2 text-left
                text-xs text-white transition-colors disabled:cursor-not-allowed
                disabled:opacity-45"
            :disabled="store.atLimit || !!busy"
            :title="newTitle"
            @click="emit('create')"
        >
            <Icon
                :name="busy === 'new' ? 'svg-spinners:ring-resize' : 'heroicons:plus'"
                size="14"
                class="text-lava shrink-0"
            />
            New mosaic
        </button>
        <NuxtLink
            :to="draftTo"
            class="text-dim hover:bg-surface-hover flex w-full items-center gap-2.5 px-3 py-2
                text-xs transition-colors hover:text-white"
            title="Play it in a mosaic that is not saved"
            @click="emit('close')"
        >
            <Icon name="heroicons:bolt" size="14" class="shrink-0" />
            Open without saving
        </NuxtLink>
    </div>
</template>
