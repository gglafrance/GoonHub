<script setup lang="ts">
import type { TagSort } from '~/types/settings';
import type { StudioListItem } from '~/types/studio';

const props = defineProps<{
    visible: boolean;
    studios: StudioListItem[];
    anchorEl: HTMLElement | null;
    currentStudioId?: number | null;
}>();

const emit = defineEmits<{
    select: [id: number];
    clear: [];
    close: [];
    create: [name: string];
}>();

const searchQuery = ref('');
// Creating a studio needs studios:manage
const perms = useMyPermissions();
const sortMode = ref<TagSort>('az');

const sortLabels: Record<TagSort, string> = {
    az: 'A-Z',
    za: 'Z-A',
    most: 'Most scenes',
    least: 'Least scenes',
};

function cycleSortMode() {
    sortMode.value = nextCountSort(sortMode.value);
}

const filteredStudios = computed(() => {
    let studios = props.studios;

    // Filter out the currently assigned studio
    if (props.currentStudioId) {
        studios = studios.filter((s) => s.id !== props.currentStudioId);
    }

    if (searchQuery.value) {
        const q = searchQuery.value.toLowerCase();
        studios = studios.filter(
            (s) =>
                s.name.toLowerCase().includes(q) ||
                (s.aliases || []).some((a) => a.toLowerCase().includes(q)),
        );
    }

    return sortByNameOrCount(studios, sortMode.value);
});

const { dropdownRef, dropdownStyle } = useAnchoredDropdown({
    visible: () => props.visible,
    anchor: () => props.anchorEl,
    close: () => emit('close'),
    onClosed: () => {
        searchQuery.value = '';
    },
});
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            ref="dropdownRef"
            class="border-border bg-panel fixed z-[9999] min-w-56 rounded-lg border shadow-xl"
            :style="dropdownStyle"
        >
            <!-- Search + Sort header -->
            <div class="border-border/50 flex items-center gap-1 border-b px-2 py-1.5">
                <input
                    v-model="searchQuery"
                    type="text"
                    placeholder="Search studios..."
                    class="min-w-0 flex-1 bg-transparent text-[11px] text-white/80
                        placeholder-white/30 outline-none"
                    @click.stop
                />
                <button
                    class="text-dim shrink-0 rounded px-1.5 py-0.5 text-[9px] transition-colors
                        hover:bg-white/5 hover:text-white/80"
                    :title="`Sort: ${sortLabels[sortMode]}`"
                    @click.stop="cycleSortMode()"
                >
                    {{ sortLabels[sortMode] }}
                </button>
            </div>

            <!-- Clear current studio option -->
            <div v-if="currentStudioId" class="border-border/50 border-b py-1">
                <button
                    class="text-lava flex w-full items-center gap-2 px-3 py-1.5 text-left
                        text-[11px] transition-colors hover:bg-white/5"
                    @click="emit('clear')"
                >
                    <Icon name="heroicons:x-mark" size="14" />
                    Remove studio
                </button>
            </div>

            <div v-if="filteredStudios.length === 0" class="px-3 py-2">
                <p class="text-dim text-[11px]">
                    {{ searchQuery ? 'No matching studios' : 'No studios available' }}
                </p>
                <button
                    v-if="searchQuery && perms.has('studios:manage')"
                    class="text-lava hover:bg-lava/10 mt-2 flex w-full items-center gap-1.5
                        rounded-md px-2 py-1.5 text-left text-[11px] transition-colors"
                    @click="emit('create', searchQuery)"
                >
                    <Icon name="heroicons:plus" size="14" />
                    Create "{{ searchQuery }}"
                </button>
            </div>
            <div v-else class="max-h-64 overflow-y-auto py-1">
                <button
                    v-for="studio in filteredStudios"
                    :key="studio.id"
                    class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[11px]
                        text-white/70 transition-colors hover:bg-white/5 hover:text-white"
                    @click="emit('select', studio.id)"
                >
                    <div class="bg-surface h-5 w-5 shrink-0 overflow-hidden rounded">
                        <img
                            v-if="studio.logo"
                            :src="studio.logo"
                            :alt="studio.name"
                            class="h-full w-full object-contain"
                        />
                        <Icon
                            v-else
                            name="heroicons:building-office-2"
                            size="12"
                            class="text-dim m-auto mt-0.5"
                        />
                    </div>
                    <span class="flex-1 truncate">{{ studio.name }}</span>
                    <span v-if="studio.scene_count" class="text-[10px] text-white/30">
                        ({{ studio.scene_count }})
                    </span>
                </button>
            </div>
        </div>
    </Teleport>
</template>
