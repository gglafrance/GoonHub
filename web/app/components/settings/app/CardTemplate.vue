<script setup lang="ts">
import type { SceneCardConfig, BadgeZone, ContentRow } from '~/types/settings';
import type { SceneListItem } from '~/types/scene';

const settingsStore = useSettingsStore();

// Sample scene data for the live preview
const sampleScene: SceneListItem = {
    id: 0,
    title: 'Sample Scene Title',
    duration: 754,
    size: 1_287_000_000,
    thumbnail_path: '',
    preview_video_path: '',
    processing_status: 'completed',
    is_corrupted: false,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
    view_count: 42,
    width: 1920,
    height: 1080,
    frame_rate: 60,
    description: 'A sample scene description for preview purposes.',
    studio: 'Sample Studio',
    tags: ['tag-1', 'tag-2', 'tag-3'],
    actors: ['Actor One', 'Actor Two'],
    markers: [
        { id: 1, label: 'Intro', color: '#FFFFFF', timestamp: 12 },
        { id: 2, label: 'Highlight', color: '#FF4D4D', timestamp: 245, end_timestamp: 301 },
        { id: 3, label: 'Finale', color: '#34D399', timestamp: 690 },
    ],
};
const sampleRating = 4;
const sampleLiked = true;
const sampleJizzCount = 7;

const config = computed<SceneCardConfig>({
    get: () => settingsStore.draft?.scene_card_config ?? settingsStore.sceneCardConfig,
    set: (val) => {
        if (settingsStore.draft) {
            settingsStore.draft.scene_card_config = val;
        }
    },
});

// File size and frame rate are offered only with their files:* permission
const perms = useMyPermissions();
const allContentFields = [
    { value: 'file_size', label: 'File size', fullOnly: false, hasMode: false },
    { value: 'added_at', label: 'Date added', fullOnly: false, hasMode: false },
    { value: 'views', label: 'Views', fullOnly: false, hasMode: false },
    { value: 'resolution', label: 'Resolution', fullOnly: false, hasMode: false },
    { value: 'frame_rate', label: 'Frame rate', fullOnly: false, hasMode: false },
    { value: 'jizz_count', label: 'O count', fullOnly: false, hasMode: false },
    { value: 'rating', label: 'Rating', fullOnly: false, hasMode: false },
    { value: 'description', label: 'Description', fullOnly: true, hasMode: false },
    { value: 'tags', label: 'Tags, markers and actors', fullOnly: false, hasMode: true },
    { value: 'actors', label: 'Actors', fullOnly: false, hasMode: true },
    { value: 'studio', label: 'Studio', fullOnly: true, hasMode: false },
];

// Fields available in split rows (exclude fullOnly items like description, studio)
const contentFields = computed(() => allowedFileFields(allContentFields, perms.has));
const splitFields = computed(() => contentFields.value.filter((f) => !f.fullOnly));
// Field of a new content row
const newRowField = computed(() =>
    fileFieldAllowed('file_size', perms.has) ? 'file_size' : 'added_at',
);

const zoneNames = ['top_left', 'top_right', 'bottom_left', 'bottom_right'] as const;
const zoneLabels: Record<string, string> = {
    top_left: 'Top left',
    top_right: 'Top right',
    bottom_left: 'Bottom left',
    bottom_right: 'Bottom right',
};

// Selected zone for editing
const selectedZone = ref<(typeof zoneNames)[number] | null>(null);

function updateZone(name: (typeof zoneNames)[number], zone: BadgeZone) {
    const newConfig = JSON.parse(JSON.stringify(config.value)) as SceneCardConfig;
    newConfig.badges[name] = zone;
    config.value = newConfig;
}

// Content rows
function addContentRow(type: 'full' | 'split') {
    const newConfig = JSON.parse(JSON.stringify(config.value)) as SceneCardConfig;
    if (type === 'full') {
        newConfig.content_rows.push({ type: 'full', field: newRowField.value });
    } else {
        newConfig.content_rows.push({ type: 'split', left: newRowField.value, right: 'added_at' });
    }
    config.value = newConfig;
}

function removeContentRow(idx: number) {
    const newConfig = JSON.parse(JSON.stringify(config.value)) as SceneCardConfig;
    newConfig.content_rows.splice(idx, 1);
    config.value = newConfig;
}

function moveContentRow(idx: number, dir: -1 | 1) {
    const newConfig = JSON.parse(JSON.stringify(config.value)) as SceneCardConfig;
    const newIdx = idx + dir;
    const rows = newConfig.content_rows;
    if (newIdx < 0 || newIdx >= rows.length) return;
    const moved = rows[idx];
    const other = rows[newIdx];
    if (moved === undefined || other === undefined) return;
    rows[idx] = other;
    rows[newIdx] = moved;
    config.value = newConfig;
}

function updateContentRow(idx: number, row: ContentRow) {
    const newConfig = JSON.parse(JSON.stringify(config.value)) as SceneCardConfig;
    newConfig.content_rows[idx] = row;
    config.value = newConfig;
}

// Tags and actors are written in full, or behind an icon
const hasMode = (field?: string) => field === 'tags' || field === 'actors';
const valueOf = (e: Event) => (e.target as HTMLSelectElement).value;
const modeOf = (e: Event) => valueOf(e) as 'short' | 'long';
</script>

<template>
    <div class="space-y-9">
        <SettingsSection title="Preview" plain>
            <div class="settings-panel flex justify-center p-6">
                <div class="w-[280px] max-w-full">
                    <SceneCard
                        :scene="sampleScene"
                        :rating="sampleRating"
                        :liked="sampleLiked"
                        :jizz-count="sampleJizzCount"
                        :completed="true"
                        :config-override="config"
                        fluid
                        preview
                    />
                </div>
            </div>
        </SettingsSection>

        <SettingsSection
            title="Badges on the thumbnail"
            description="Up to a grid of badges in each corner."
            plain
        >
            <div class="grid gap-3 sm:grid-cols-2">
                <SettingsAppCardTemplateBadgeZoneEditor
                    v-for="zoneName in zoneNames"
                    :key="zoneName"
                    :zone="config.badges[zoneName]"
                    :label="zoneLabels[zoneName] ?? zoneName"
                    :open="selectedZone === zoneName"
                    @update:zone="(zone) => updateZone(zoneName, zone)"
                    @toggle="selectedZone = selectedZone === zoneName ? null : zoneName"
                />
            </div>
        </SettingsSection>

        <SettingsSection
            title="Lines under the title"
            description="One piece of information per line, or two side by side."
        >
            <template #actions>
                <button type="button" class="settings-button" @click="addContentRow('full')">
                    <Icon name="heroicons:plus" size="15" />
                    One per line
                </button>
                <button type="button" class="settings-button" @click="addContentRow('split')">
                    <Icon name="heroicons:plus" size="15" />
                    Two side by side
                </button>
            </template>
            <p v-if="!config.content_rows.length" class="text-dim px-5 py-6 text-[13px]">
                Only the title is shown.
            </p>
            <div
                v-for="(row, idx) in config.content_rows"
                :key="idx"
                class="flex items-center gap-3 px-4 py-2.5 sm:px-5"
            >
                <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2">
                    <template v-if="row.type === 'full'">
                        <select
                            :value="row.field"
                            aria-label="Information"
                            class="settings-select h-8 w-auto max-w-full text-[13px]"
                            @change="(e) => updateContentRow(idx, { ...row, field: valueOf(e) })"
                        >
                            <option v-for="f in contentFields" :key="f.value" :value="f.value">
                                {{ f.label }}
                            </option>
                        </select>
                        <select
                            v-if="hasMode(row.field)"
                            :value="row.mode || 'long'"
                            aria-label="How it is shown"
                            class="settings-select h-8 w-auto max-w-full text-[13px]"
                            @change="(e) => updateContentRow(idx, { ...row, mode: modeOf(e) })"
                        >
                            <option value="short">Icon and list on hover</option>
                            <option value="long">Written in full</option>
                        </select>
                    </template>
                    <template v-else>
                        <select
                            :value="row.left"
                            aria-label="Left"
                            class="settings-select h-8 w-auto max-w-full text-[13px]"
                            @change="
                                (e) =>
                                    updateContentRow(idx, {
                                        ...row,
                                        left: valueOf(e),
                                        left_mode: hasMode(valueOf(e)) ? 'short' : undefined,
                                    })
                            "
                        >
                            <option v-for="f in splitFields" :key="f.value" :value="f.value">
                                {{ f.label }}
                            </option>
                        </select>
                        <select
                            v-if="hasMode(row.left)"
                            :value="row.left_mode || 'short'"
                            aria-label="How the left one is shown"
                            class="settings-select h-8 w-auto max-w-full text-[13px]"
                            @change="(e) => updateContentRow(idx, { ...row, left_mode: modeOf(e) })"
                        >
                            <option value="short">Icon and list on hover</option>
                            <option value="long">Written in full</option>
                        </select>
                        <span class="text-dim text-[13px]">and</span>
                        <select
                            :value="row.right"
                            aria-label="Right"
                            class="settings-select h-8 w-auto max-w-full text-[13px]"
                            @change="
                                (e) =>
                                    updateContentRow(idx, {
                                        ...row,
                                        right: valueOf(e),
                                        right_mode: hasMode(valueOf(e)) ? 'short' : undefined,
                                    })
                            "
                        >
                            <option v-for="f in splitFields" :key="f.value" :value="f.value">
                                {{ f.label }}
                            </option>
                        </select>
                        <select
                            v-if="hasMode(row.right)"
                            :value="row.right_mode || 'short'"
                            aria-label="How the right one is shown"
                            class="settings-select h-8 w-auto max-w-full text-[13px]"
                            @change="
                                (e) => updateContentRow(idx, { ...row, right_mode: modeOf(e) })
                            "
                        >
                            <option value="short">Icon and list on hover</option>
                            <option value="long">Written in full</option>
                        </select>
                    </template>
                </div>
                <div class="flex shrink-0">
                    <button
                        type="button"
                        class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                            transition-colors hover:bg-white/8 hover:text-white
                            disabled:pointer-events-none disabled:opacity-25"
                        :disabled="idx === 0"
                        title="Move up"
                        @click="moveContentRow(idx, -1)"
                    >
                        <Icon name="heroicons:chevron-up" size="16" />
                    </button>
                    <button
                        type="button"
                        class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                            transition-colors hover:bg-white/8 hover:text-white
                            disabled:pointer-events-none disabled:opacity-25"
                        :disabled="idx === config.content_rows.length - 1"
                        title="Move down"
                        @click="moveContentRow(idx, 1)"
                    >
                        <Icon name="heroicons:chevron-down" size="16" />
                    </button>
                    <button
                        type="button"
                        class="text-dim flex h-8 w-8 shrink-0 items-center justify-center rounded-lg
                            transition-colors hover:bg-white/8 hover:text-white
                            disabled:pointer-events-none disabled:opacity-25"
                        title="Remove"
                        @click="removeContentRow(idx)"
                    >
                        <Icon name="heroicons:x-mark" size="16" />
                    </button>
                </div>
            </div>
        </SettingsSection>
    </div>
</template>
