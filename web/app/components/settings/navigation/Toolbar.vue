<script setup lang="ts">
// Actions on the selected entry, the keyboard and touch alternative to the drag and drop: move
// left/right, move to a zone, into a folder or to Hidden, show again; for a folder, its name,
// its icon and dissolving it (its items take its place).
const editor = useNavLayoutEditorContext();

const entry = computed(() => editor.selected.value);
const folderId = computed(() => (entry.value ? navFolderRefId(entry.value) : null));
const folder = computed(() =>
    folderId.value ? editor.draft.value.folders.find((f) => f.id === folderId.value) : undefined,
);
const item = computed(() =>
    entry.value && !folderId.value ? NAV_ITEMS_BY_ID.get(entry.value) : undefined,
);
const position = computed(() =>
    entry.value ? findNavEntry(editor.draft.value, entry.value) : null,
);
const listLength = computed(() => {
    const loc = position.value?.loc;
    if (!loc) return 0;
    if (loc.kind === 'zone') return editor.draft.value.bars[loc.bar][loc.zone].length;
    if (loc.kind === 'hidden') return editor.draft.value.hidden.length;
    return editor.draft.value.folders.find((f) => f.id === loc.folderId)?.items.length ?? 0;
});
const isHidden = computed(() => position.value?.loc.kind === 'hidden');

const moveOptions = computed(() => {
    const e = entry.value;
    if (!e) return [];
    const options: { value: string; label: string }[] = [];
    for (const bar of NAV_BARS) {
        for (const zone of NAV_ZONES) {
            const loc = { kind: 'zone' as const, bar, zone };
            if (editor.canPlace(e, loc)) {
                options.push({
                    value: navLocationKey(loc),
                    label: `${NAV_BAR_LABELS[bar]}, ${NAV_ZONE_LABELS[zone]}`,
                });
            }
        }
    }
    for (const f of editor.draft.value.folders) {
        const loc = { kind: 'folder' as const, folderId: f.id };
        if (editor.canPlace(e, loc)) {
            options.push({ value: navLocationKey(loc), label: `Folder: ${f.name}` });
        }
    }
    if (editor.canPlace(e, { kind: 'hidden' })) options.push({ value: 'hidden', label: 'Hidden' });
    return options;
});
const currentKey = computed(() => (position.value ? navLocationKey(position.value.loc) : ''));

// Folder name and icon, applied as typed (an invalid name is kept in the field only)
const name = ref('');
watch(
    folder,
    (f) => {
        if (f && f.name !== name.value.trim()) name.value = f.name;
    },
    { immediate: true },
);
const nameValid = computed(() => cleanFolderName(name.value) !== null);

function setDraft(next: typeof editor.draft.value) {
    editor.draft.value = next;
}

function shift(delta: -1 | 1) {
    if (entry.value) setDraft(shiftNavEntry(editor.draft.value, entry.value, delta));
}

function moveTo(key: string) {
    const loc = parseNavLocationKey(key);
    if (entry.value && loc) editor.move(entry.value, loc);
}

function show() {
    if (entry.value) setDraft(showNavItem(editor.draft.value, entry.value));
}

function rename() {
    const f = folder.value;
    if (f && nameValid.value)
        setDraft(updateNavFolder(editor.draft.value, f.id, name.value, f.icon));
}

function setIcon(icon: string) {
    const f = folder.value;
    if (f) setDraft(updateNavFolder(editor.draft.value, f.id, f.name, icon));
}

function dissolve() {
    const f = folder.value;
    if (!f) return;
    setDraft(dissolveNavFolder(editor.draft.value, f.id));
    editor.select(null);
}

const buttonClass = 'settings-button h-8 px-3';
</script>

<template>
    <!-- Floats above the save bar: the selected item can be far from the end of the page -->
    <div
        v-if="entry && (item || folder)"
        class="settings-panel bg-elevated fixed inset-x-3 z-30 mx-auto max-h-[45dvh] max-w-2xl
            space-y-4 overflow-y-auto border-white/25 p-4 shadow-2xl shadow-black/60"
        :style="{ bottom: 'calc(var(--app-bottom-clear, 0px) + 5rem)' }"
    >
        <div class="flex items-center justify-between gap-2">
            <div class="flex min-w-0 items-center gap-2 text-sm font-semibold text-white">
                <Icon
                    :name="folder ? folder.icon || 'heroicons:folder' : item!.icon"
                    size="16"
                    class="text-lava shrink-0"
                />
                <span class="truncate">{{ folder ? `Folder ${folder.name}` : item!.label }}</span>
                <span
                    v-if="item?.required"
                    class="text-dim rounded-full border border-white/10 px-2 py-px text-xs
                        font-medium"
                >
                    Always shown
                </span>
            </div>
            <button
                type="button"
                class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                    hover:bg-white/8 hover:text-white"
                aria-label="Close the selection"
                @click="editor.select(null)"
            >
                <Icon name="heroicons:x-mark" size="16" />
            </button>
        </div>

        <div class="flex flex-wrap items-center gap-2">
            <button
                type="button"
                :class="buttonClass"
                :disabled="!position || position.index === 0"
                aria-label="Move left"
                @click="shift(-1)"
            >
                <Icon name="heroicons:arrow-left" size="15" />
                Left
            </button>
            <button
                type="button"
                :class="buttonClass"
                :disabled="!position || position.index >= listLength - 1"
                aria-label="Move right"
                @click="shift(1)"
            >
                Right
                <Icon name="heroicons:arrow-right" size="15" />
            </button>
            <select
                :value="currentKey"
                aria-label="Move to"
                class="settings-select h-8 w-60 max-w-full text-[13px]"
                @change="moveTo(($event.target as HTMLSelectElement).value)"
            >
                <option v-for="opt in moveOptions" :key="opt.value" :value="opt.value">
                    {{ opt.label }}
                </option>
            </select>
            <button v-if="isHidden" type="button" :class="buttonClass" @click="show">
                <Icon name="heroicons:eye" size="15" />
                Show again
            </button>
        </div>

        <div v-if="folder" class="border-border space-y-3 border-t pt-3">
            <div class="flex flex-wrap items-end gap-2">
                <label class="flex flex-col gap-1">
                    <span class="text-[13px] font-medium text-white">Name</span>
                    <input
                        v-model="name"
                        type="text"
                        :maxlength="MAX_NAV_FOLDER_NAME_LENGTH"
                        class="settings-input w-56"
                        :class="{ '!border-lava/60': !nameValid }"
                        @input="rename"
                    />
                </label>
                <button type="button" :class="buttonClass" @click="dissolve">
                    <Icon name="heroicons:arrows-pointing-out" size="15" />
                    Dissolve folder
                </button>
            </div>
            <div>
                <div class="mb-1.5 text-[13px] font-medium text-white">Icon</div>
                <div class="flex flex-wrap gap-1" role="radiogroup" aria-label="Folder icon">
                    <button
                        v-for="icon in NAV_FOLDER_ICONS"
                        :key="icon"
                        type="button"
                        role="radio"
                        :aria-checked="(folder.icon || 'heroicons:folder') === icon"
                        :aria-label="icon.replace('heroicons:', '')"
                        class="flex h-9 w-9 items-center justify-center rounded-md border
                            transition-all"
                        :class="
                            (folder.icon || 'heroicons:folder') === icon
                                ? 'border-lava/50 bg-lava/10 text-lava'
                                : 'border-border text-dim hover:border-lava/30 hover:text-white'
                        "
                        @click="setIcon(icon)"
                    >
                        <Icon :name="icon" size="16" />
                    </button>
                </div>
            </div>
        </div>
        <p v-else-if="item && !item.folderable" class="text-dim text-[13px]">
            This item opens a panel: it cannot go into a folder.
        </p>
    </div>
</template>
