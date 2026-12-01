<script setup lang="ts">
import type { ProfileBlockOption, ProfileLayoutBlock } from '~/types/profile';
import type { Audience } from '~/types/social';
import type { BlockPosition } from '~/utils/profileLayout';

// Settings of the selected block: shown or hidden, the "Private" placeholder, its options
// (the block re-renders with live data as they change, fetched after a short pause), the
// content of a showcase, the custom list it shows, and who can see it (the audience of its
// privacy item, shared by the blocks of the same kind). Everything goes to the draft.
const props = defineProps<{ block: ProfileLayoutBlock; at: BlockPosition }>();
const editor = useProfileEditorContext();

const info = computed(() => editor.typeInfo(props.block.type));
const label = computed(() => editor.blockLabel(props.block));
const canLayout = computed(() => editor.can.value.layout);
const isList = computed(() => props.block.type === 'custom_list');
const list = computed(() =>
    isList.value
        ? editor.state.value.lists.find((l) => l.id === Number(props.block.config.list_id))
        : undefined,
);
const privacy = computed(() => editor.state.value.privacy);
const item = computed(() =>
    isList.value ? undefined : privacy.value.items.find((i) => i.key === info.value?.privacy_item),
);
const audience = computed(() =>
    item.value ? (editor.draft.value.privacy[item.value.key] ?? item.value.audience) : undefined,
);
const audienceLabel = (a: Audience) =>
    privacy.value.audiences.find((x) => x.value === a)?.label ?? a;
const audienceOptions = computed(() =>
    privacy.value.audiences.map((a) => ({
        value: a.value,
        label: a.value === item.value?.default ? `${a.label} (default)` : a.label,
    })),
);
const sharing = computed(() => {
    const key = info.value?.privacy_item;
    if (!key || isList.value) return 0;
    let n = 0;
    for (const t of editor.draft.value.tabs) {
        for (const s of t.sections ?? []) {
            for (const col of s.columns) {
                for (const b of col) {
                    if (b.id !== props.block.id && editor.typeInfo(b.type)?.privacy_item === key)
                        n++;
                }
            }
        }
    }
    return n;
});
const listOptions = computed(() =>
    editor.state.value.lists.map((l) => ({ value: l.id, label: l.title })),
);
const listsOpen = ref(false);

function set(patch: Partial<ProfileLayoutBlock>, group?: string) {
    editor.updateSections((s) => replaceBlockAt(s, props.at, { ...props.block, ...patch }), group);
}

function setOption(opt: ProfileBlockOption, value: string | number) {
    set(
        { config: { ...props.block.config, [opt.key]: value } },
        `opt:${props.block.id}:${opt.key}`,
    );
}

const valueOf = (opt: ProfileBlockOption) => props.block.config[opt.key] ?? opt.default;

function onAudience(value: string | number) {
    const key = item.value?.key;
    if (!key) return;
    editor.commit({
        ...editor.draft.value,
        privacy: { ...editor.draft.value.privacy, [key]: String(value) as Audience },
    });
}

function duplicate() {
    const copy = editor.newId('b');
    editor.updateSections((s) => duplicateBlockAt(s, props.at, copy));
    editor.select({ kind: 'block', id: copy });
}

function remove() {
    editor.updateSections((s) => removeBlockAt(s, props.at));
    editor.select(null);
    editor.announce(`${label.value} removed. Undo with Ctrl+Z.`);
}

const field = 'text-dim block space-y-1 text-[11px]';
</script>

<template>
    <div class="space-y-4">
        <p v-if="info?.description" class="text-dim text-[11px]">{{ info.description }}</p>

        <div v-if="canLayout" class="space-y-2">
            <label class="flex items-center justify-between gap-3 text-xs text-white">
                Shown on the profile
                <UiToggle
                    :model-value="block.visible"
                    @update:model-value="set({ visible: $event })"
                />
            </label>
            <label class="flex items-center justify-between gap-3 text-xs text-white">
                <span>
                    “Private” placeholder
                    <span class="text-dim block text-[10px]">
                        Viewers who may not see it get a placeholder instead of nothing
                    </span>
                </span>
                <UiToggle
                    :model-value="block.locked_placeholder"
                    @update:model-value="set({ locked_placeholder: $event })"
                />
            </label>
        </div>

        <div v-if="canLayout && info?.options.length" class="space-y-3">
            <template v-for="opt in info.options" :key="opt.key">
                <label v-if="opt.key === 'list_id'" :class="field">
                    <span>{{ opt.label }}</span>
                    <UiSelectMenu
                        :model-value="Number(block.config.list_id ?? 0)"
                        :options="listOptions"
                        @update:model-value="setOption(opt, Number($event))"
                    />
                </label>
                <div v-else-if="opt.kind === 'int'" :class="field">
                    <div class="flex justify-between">
                        <span>{{ opt.label }}</span>
                        <span class="font-mono text-white">{{ valueOf(opt) }}</span>
                    </div>
                    <input
                        type="range"
                        :min="opt.min"
                        :max="opt.max"
                        step="1"
                        :value="valueOf(opt)"
                        :aria-label="opt.label"
                        class="accent-lava w-full"
                        @input="setOption(opt, Number(($event.target as HTMLInputElement).value))"
                    />
                </div>
                <div v-else :class="field">
                    <span>{{ opt.label }}</span>
                    <div
                        v-if="(opt.choices?.length ?? 0) <= 4"
                        class="border-border flex rounded-md border p-0.5"
                        role="radiogroup"
                        :aria-label="opt.label"
                    >
                        <button
                            v-for="c in opt.choices"
                            :key="c.value"
                            type="button"
                            role="radio"
                            :aria-checked="valueOf(opt) === c.value"
                            class="flex-1 rounded px-1.5 py-1 text-[11px] transition-colors"
                            :class="
                                valueOf(opt) === c.value
                                    ? 'bg-lava/15 text-lava'
                                    : 'text-dim hover:text-white'
                            "
                            @click="setOption(opt, c.value)"
                        >
                            {{ c.label }}
                        </button>
                    </div>
                    <UiSelectMenu
                        v-else
                        :model-value="valueOf(opt)"
                        :options="opt.choices ?? []"
                        @update:model-value="setOption(opt, $event)"
                    />
                </div>
            </template>
        </div>

        <div v-if="block.type === 'favorite_scenes' || block.type === 'favorite_markers'">
            <p
                v-if="!editor.can.value.edit || !editor.can.value.scenes"
                class="text-dim text-[11px]"
            >
                Picking favorites needs a permission you do not have.
            </p>
            <ProfileEditShowcase
                v-else
                :kind="block.type === 'favorite_scenes' ? 'scenes' : 'markers'"
            />
        </div>

        <div v-if="item" :class="field">
            <span>Who can see it</span>
            <UiSelectMenu
                :model-value="audience ?? item.audience"
                :options="audienceOptions"
                @update:model-value="onAudience"
            />
            <span class="block text-[10px]">
                Privacy item “{{ item.label }}”{{
                    sharing ? `, shared with ${sharing} other block${sharing > 1 ? 's' : ''}` : ''
                }}. Use View as to check the result.
            </span>
        </div>
        <div v-else-if="list" class="text-dim space-y-1 text-[11px]">
            <div>
                List audience: <span class="text-white">{{ audienceLabel(list.audience) }}</span>
            </div>
            <div v-if="list.dependencies.length">
                Also needs:
                <span v-for="d in list.dependencies" :key="d.key" class="mr-1 text-white">
                    {{ d.label }} ({{
                        audienceLabel(editor.draft.value.privacy[d.key] ?? d.audience)
                    }})
                </span>
            </div>
        </div>
        <button
            v-if="isList && editor.can.value.scenes"
            type="button"
            class="text-dim hover:text-lava flex items-center gap-1 text-[11px]"
            @click="listsOpen = true"
        >
            <Icon name="heroicons:queue-list" size="12" />
            Edit the custom lists
        </button>

        <div v-if="canLayout" class="border-border flex gap-2 border-t pt-3">
            <button
                type="button"
                class="border-border hover:border-lava/40 flex items-center gap-1 rounded-md border
                    px-2 py-1 text-[11px] text-white"
                @click="duplicate"
            >
                <Icon name="heroicons:document-duplicate" size="12" />
                Duplicate
            </button>
            <button
                type="button"
                class="border-border hover:border-lava/40 hover:text-lava flex items-center gap-1
                    rounded-md border px-2 py-1 text-[11px] text-white"
                @click="remove"
            >
                <Icon name="heroicons:trash" size="12" />
                Remove
            </button>
        </div>
        <p class="text-dim text-[10px]">
            Keyboard: focus the move handle of the block, press Space, then the arrow keys.
        </p>
        <ProfileEditorListsModal :visible="listsOpen" @close="listsOpen = false" />
    </div>
</template>
