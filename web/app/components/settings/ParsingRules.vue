<script setup lang="ts">
import type { ParsingRule, ParsingPreset, ParsingRuleType } from '~/types/parsing-rules';
import { RULE_TYPE_INFO } from '~/types/parsing-rules';

const settingsStore = useSettingsStore();
const { generateId, applyRules, getBuiltInPresets } = useParsingRulesEngine();

// Local state backed by draft
const selectedPresetId = computed({
    get: () => settingsStore.draft?.parsing_rules?.activePresetId ?? null,
    set: (val) => {
        if (settingsStore.draft?.parsing_rules)
            settingsStore.draft.parsing_rules.activePresetId = val;
    },
});
const localPresets = computed({
    get: () => settingsStore.draft?.parsing_rules?.presets ?? [],
    set: (val) => {
        if (settingsStore.draft?.parsing_rules) settingsStore.draft.parsing_rules.presets = val;
    },
});
const showSaveModal = ref(false);
const showNewPresetModal = ref(false);
const showAddMenu = ref(false);
const previewInput = ref(
    'Dakota Tyler - [BaDoinkVR-VR2Normal] - [2022] - The Magic Number[x265].mkv',
);
const draggedIndex = ref<number | null>(null);
const addButtonRef = ref<HTMLElement | null>(null);
const addMenuRef = ref<HTMLElement | null>(null);
const dropdownStyle = ref<{ top: string; left: string }>({ top: '0px', left: '0px' });
let clickTimeout: ReturnType<typeof setTimeout> | null = null;

// Rule type options for add menu - categorized
const ruleCategories = [
    {
        label: 'Removal',
        types: [
            'remove_brackets',
            'remove_numbers',
            'remove_years',
            'remove_special_chars',
            'remove_stopwords',
            'remove_duplicates',
        ] as ParsingRuleType[],
    },
    {
        label: 'Transform',
        types: ['regex_remove', 'text_replace'] as ParsingRuleType[],
    },
    {
        label: 'Filter',
        types: ['word_length_filter', 'case_normalize'] as ParsingRuleType[],
    },
];

// Computed
const currentPreset = computed(() => {
    if (!selectedPresetId.value) return null;
    return localPresets.value.find((p) => p.id === selectedPresetId.value) || null;
});

const customPresets = computed(() => localPresets.value.filter((p) => !p.isBuiltIn));

const previewOutput = computed(() => {
    if (!currentPreset.value || !previewInput.value) return previewInput.value;
    return applyRules(previewInput.value, currentPreset.value.rules);
});

const enabledRulesCount = computed(() => {
    if (!currentPreset.value) return 0;
    return currentPreset.value.rules.filter((r) => r.enabled).length;
});

const totalRulesCount = computed(() => {
    if (!currentPreset.value) return 0;
    return currentPreset.value.rules.length;
});

// Dropdown positioning
function updateDropdownPosition() {
    if (!addButtonRef.value) return;
    const rect = addButtonRef.value.getBoundingClientRect();
    // Kept inside the window when the button is near its bottom
    const height = addMenuRef.value?.offsetHeight ?? 0;
    dropdownStyle.value = {
        top: `${Math.max(8, Math.min(rect.bottom + 8, window.innerHeight - height - 8))}px`,
        left: `${Math.max(8, rect.right - 256)}px`, // 256px = w-64
    };
}

// Close add menu when clicking outside
function handleClickOutside(event: MouseEvent) {
    const target = event.target as Node;
    if (
        addMenuRef.value &&
        !addMenuRef.value.contains(target) &&
        addButtonRef.value &&
        !addButtonRef.value.contains(target)
    ) {
        showAddMenu.value = false;
    }
}

// Toggle dropdown with position update
function toggleAddMenu() {
    if (!showAddMenu.value) {
        updateDropdownPosition();
    }
    showAddMenu.value = !showAddMenu.value;
}

watch(
    () => showAddMenu.value,
    (open) => {
        if (open) {
            nextTick(updateDropdownPosition);
            clickTimeout = setTimeout(
                () => document.addEventListener('click', handleClickOutside),
                0,
            );
            window.addEventListener('scroll', updateDropdownPosition, true);
            window.addEventListener('resize', updateDropdownPosition);
        } else {
            if (clickTimeout) {
                clearTimeout(clickTimeout);
                clickTimeout = null;
            }
            document.removeEventListener('click', handleClickOutside);
            window.removeEventListener('scroll', updateDropdownPosition, true);
            window.removeEventListener('resize', updateDropdownPosition);
        }
    },
);

onBeforeUnmount(() => {
    if (clickTimeout) {
        clearTimeout(clickTimeout);
        clickTimeout = null;
    }
    document.removeEventListener('click', handleClickOutside);
    window.removeEventListener('scroll', updateDropdownPosition, true);
    window.removeEventListener('resize', updateDropdownPosition);
});

// Data comes from draft - no separate loading needed

// Select a preset
function selectPreset(presetId: string | null) {
    selectedPresetId.value = presetId;

    // If selecting a built-in preset, copy it to local presets if not already there
    if (presetId) {
        const builtIn = getBuiltInPresets().find((p) => p.id === presetId);
        if (builtIn && !localPresets.value.find((p) => p.id === presetId)) {
            localPresets.value.push(JSON.parse(JSON.stringify(builtIn)));
        }
    }
}

// Add a new rule
function addRule(type: ParsingRuleType) {
    if (!currentPreset.value) return;

    const newRule: ParsingRule = {
        id: generateId(),
        type,
        enabled: true,
        order: currentPreset.value.rules.length,
        config: type === 'case_normalize' ? { caseType: 'lower' } : {},
    };

    const preset = localPresets.value.find((p) => p.id === currentPreset.value!.id);
    if (preset) {
        preset.rules.push(newRule);
    }

    showAddMenu.value = false;
}

// Update a rule
function updateRule(ruleId: string, updated: ParsingRule) {
    if (!currentPreset.value) return;

    const preset = localPresets.value.find((p) => p.id === currentPreset.value!.id);
    if (!preset) return;

    const ruleIndex = preset.rules.findIndex((r) => r.id === ruleId);
    if (ruleIndex !== -1) {
        preset.rules[ruleIndex] = updated;
    }
}

// Toggle rule enabled state
function toggleRule(ruleId: string) {
    if (!currentPreset.value) return;

    const presetIndex = localPresets.value.findIndex((p) => p.id === currentPreset.value!.id);
    if (presetIndex === -1) return;

    const preset = localPresets.value[presetIndex];
    if (!preset) return;

    const ruleIndex = preset.rules.findIndex((r) => r.id === ruleId);
    const rule = preset.rules[ruleIndex];
    if (ruleIndex !== -1 && rule) {
        rule.enabled = !rule.enabled;
    }
}

// Delete a rule
function deleteRule(ruleId: string) {
    if (!currentPreset.value) return;

    const presetIndex = localPresets.value.findIndex((p) => p.id === currentPreset.value!.id);
    if (presetIndex === -1) return;

    const preset = localPresets.value[presetIndex];
    if (!preset) return;

    preset.rules = preset.rules.filter((r) => r.id !== ruleId);

    // Update order values
    preset.rules.forEach((r, i) => {
        r.order = i;
    });
}

// Drag and drop
function handleDragStart(index: number) {
    draggedIndex.value = index;
}

function handleDragOver(e: DragEvent, index: number) {
    e.preventDefault();
    if (draggedIndex.value === null || draggedIndex.value === index) return;

    if (!currentPreset.value) return;

    const presetIndex = localPresets.value.findIndex((p) => p.id === currentPreset.value!.id);
    if (presetIndex === -1) return;

    const preset = localPresets.value[presetIndex];
    if (!preset) return;

    const rules = [...preset.rules];
    const draggedRule = rules[draggedIndex.value];
    if (!draggedRule) return;

    rules.splice(draggedIndex.value, 1);
    rules.splice(index, 0, draggedRule);

    // Update order values
    rules.forEach((r, i) => {
        r.order = i;
    });

    preset.rules = rules;
    draggedIndex.value = index;
}

function handleDragEnd() {
    draggedIndex.value = null;
}

// Create a new empty preset
function handleCreateNewPreset(name: string) {
    const newPreset: ParsingPreset = {
        id: generateId(),
        name,
        isBuiltIn: false,
        rules: [],
    };

    localPresets.value.push(newPreset);
    selectedPresetId.value = newPreset.id;
    showNewPresetModal.value = false;
}

// Save as new preset (copy current rules)
function handleSaveAsPreset(name: string) {
    const newPreset: ParsingPreset = {
        id: generateId(),
        name,
        isBuiltIn: false,
        rules: currentPreset.value ? JSON.parse(JSON.stringify(currentPreset.value.rules)) : [],
    };

    localPresets.value.push(newPreset);
    selectedPresetId.value = newPreset.id;
    showSaveModal.value = false;
}

// Delete preset
function deletePreset() {
    if (!currentPreset.value || currentPreset.value.isBuiltIn) return;

    localPresets.value = localPresets.value.filter((p) => p.id !== currentPreset.value!.id);
    selectedPresetId.value = null;
}
</script>

<template>
    <div>
        <SettingsLoading v-if="!settingsStore.draft?.parsing_rules" />
        <div v-else class="space-y-9">
            <SettingsSection>
                <SettingsRow label="Preset" for="parsing-preset">
                    <select
                        id="parsing-preset"
                        :value="selectedPresetId ?? ''"
                        class="settings-select w-56 max-w-full"
                        @change="selectPreset(($event.target as HTMLSelectElement).value || null)"
                    >
                        <option value="">No rules</option>
                        <optgroup label="Built-in">
                            <option
                                v-for="preset in getBuiltInPresets()"
                                :key="preset.id"
                                :value="preset.id"
                            >
                                {{ preset.name }}
                            </option>
                        </optgroup>
                        <optgroup v-if="customPresets.length" label="Yours">
                            <option
                                v-for="preset in customPresets"
                                :key="preset.id"
                                :value="preset.id"
                            >
                                {{ preset.name }}
                            </option>
                        </optgroup>
                    </select>
                </SettingsRow>
                <div class="flex flex-wrap justify-end gap-2 px-4 py-3 sm:px-5">
                    <button
                        v-if="currentPreset && !currentPreset.isBuiltIn"
                        type="button"
                        class="settings-button-danger mr-auto"
                        @click="deletePreset"
                    >
                        <Icon name="heroicons:trash" size="15" />
                        Delete
                    </button>
                    <button
                        v-if="currentPreset"
                        type="button"
                        class="settings-button"
                        @click="showSaveModal = true"
                    >
                        <Icon name="heroicons:document-duplicate" size="15" />
                        Duplicate
                    </button>
                    <button
                        type="button"
                        class="settings-button"
                        @click="showNewPresetModal = true"
                    >
                        <Icon name="heroicons:plus" size="15" />
                        New preset
                    </button>
                </div>
            </SettingsSection>

            <template v-if="currentPreset">
                <SettingsSection title="Try it">
                    <div class="space-y-4 p-4 sm:p-5">
                        <label class="block">
                            <span class="mb-1.5 block text-sm font-medium text-white">
                                File name
                            </span>
                            <input
                                v-model="previewInput"
                                type="text"
                                class="settings-input w-full font-mono text-[13px]"
                            />
                        </label>
                        <div>
                            <div class="mb-1.5 text-sm font-medium text-white">Result</div>
                            <code
                                class="border-emerald/25 bg-emerald/8 text-emerald block rounded-lg
                                    border px-3 py-2 font-mono text-[13px] break-words"
                            >
                                {{ previewOutput || '(nothing left)' }}
                            </code>
                        </div>
                    </div>
                </SettingsSection>

                <SettingsSection
                    title="Rules"
                    :description="
                        totalRulesCount
                            ? `Applied from top to bottom, ${enabledRulesCount} of ${totalRulesCount} on. Drag to reorder.`
                            : undefined
                    "
                >
                    <template #actions>
                        <button
                            ref="addButtonRef"
                            type="button"
                            class="settings-button"
                            :aria-expanded="showAddMenu"
                            @click="toggleAddMenu"
                        >
                            <Icon name="heroicons:plus" size="15" />
                            Add a rule
                        </button>
                    </template>
                    <p
                        v-if="!currentPreset.rules.length"
                        class="text-dim px-5 py-8 text-center text-[13px]"
                    >
                        No rule yet: file names are used as they are.
                    </p>
                    <div
                        v-for="(rule, index) in currentPreset.rules"
                        :key="rule.id"
                        draggable="true"
                        @dragstart="handleDragStart(index)"
                        @dragover="(e) => handleDragOver(e, index)"
                        @dragend="handleDragEnd"
                    >
                        <SettingsParsingRulesRuleRow
                            :rule="rule"
                            :index="index"
                            :is-dragging="draggedIndex === index"
                            @update="updateRule(rule.id, $event)"
                            @delete="deleteRule(rule.id)"
                            @toggle="toggleRule(rule.id)"
                        />
                    </div>
                </SettingsSection>
            </template>
        </div>

        <!-- Rule types -->
        <Teleport to="body">
            <div
                v-if="showAddMenu"
                ref="addMenuRef"
                class="settings-page border-border-hover bg-elevated fixed z-50 max-h-[60vh] w-64
                    overflow-y-auto rounded-xl border p-1.5 shadow-2xl"
                :style="dropdownStyle"
            >
                <div
                    v-for="category in ruleCategories"
                    :key="category.label"
                    class="mb-1 last:mb-0"
                >
                    <div class="text-dim px-3 pt-2 pb-1 text-xs font-medium">
                        {{ category.label }}
                    </div>
                    <button
                        v-for="type in category.types"
                        :key="type"
                        type="button"
                        class="block w-full rounded-lg px-3 py-1.5 text-left text-sm text-white
                            transition-colors hover:bg-white/8"
                        @click="addRule(type)"
                    >
                        {{ RULE_TYPE_INFO[type].label }}
                    </button>
                </div>
            </div>
        </Teleport>

        <!-- Save As modal -->
        <SettingsParsingRulesPresetSaveModal
            :visible="showSaveModal"
            title="Duplicate the preset"
            description="The copy has the same rules, under another name."
            @close="showSaveModal = false"
            @save="handleSaveAsPreset"
        />

        <!-- New Preset modal -->
        <SettingsParsingRulesPresetSaveModal
            :visible="showNewPresetModal"
            title="New preset"
            description="It starts without any rule."
            @close="showNewPresetModal = false"
            @save="handleCreateNewPreset"
        />
    </div>
</template>
