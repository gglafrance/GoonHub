<script setup lang="ts">
import type { TvEditorScope } from '~/composables/api/useApiTv';
import type { TvEditorChannel } from '~/types/tv';

// Channels of the TV (docs/TV_CHANNELS.md): those of the instance (Settings > Play > TV channels) or
// the user's own (/tv/channels). The list, or the form of the channel being edited.
const props = defineProps<{ scope: TvEditorScope }>();

const tv = useTvStore();
const editor = useTvChannelEditor(props.scope);
const { data, channels, full, error, busy } = editor;

/** Channel being edited, 'new' for one being made */
const editing = ref<TvEditorChannel | 'new' | null>(null);
const deleting = ref<TvEditorChannel | null>(null);
const drag = useDragReorder(editor.move);

const saved = (channel: TvEditorChannel) => {
    editor.put(channel);
    editing.value = null;
};
const confirmDelete = () => {
    const channel = deleting.value;
    deleting.value = null;
    if (channel) void editor.remove(channel.id);
};
</script>

<template>
    <div class="space-y-4">
        <ErrorAlert v-if="error" :message="error" />
        <p v-if="!data && !error" class="text-dim text-[13px]">Loading...</p>

        <TvManageForm
            v-else-if="data && editing"
            :key="editing === 'new' ? 0 : editing.id"
            :scope="scope"
            :channel="editing === 'new' ? null : editing"
            :info="data"
            @saved="saved"
            @changed="editor.put"
            @close="editing = null"
        />

        <template v-else-if="data">
            <p
                v-if="scope === 'instance' && tv.status && !tv.status.enabled"
                class="border-border text-muted rounded-lg border px-3.5 py-2.5 text-[13px]"
            >
                The TV is off: channels can be prepared here, and start once it is turned on in
                Settings &gt; TV.
            </p>
            <div class="flex flex-wrap items-center gap-2">
                <p class="text-dim text-[13px]">
                    {{ channels.length }} of {{ data.max_channels }} channels
                </p>
                <button
                    v-if="channels.length > 1"
                    type="button"
                    class="settings-button ml-auto"
                    :disabled="busy !== null"
                    title="Numbers the channels in the order of the list"
                    @click="editor.renumber()"
                >
                    Number in order
                </button>
                <button
                    type="button"
                    class="settings-button-primary"
                    :class="{ 'ml-auto': channels.length < 2 }"
                    :disabled="full"
                    @click="editing = 'new'"
                >
                    New channel
                </button>
            </div>

            <ul v-if="channels.length" class="space-y-2">
                <li
                    v-for="(c, i) in channels"
                    :key="c.id"
                    v-bind="drag.handlers(i)"
                    :class="{
                        'opacity-40': drag.dragIndex.value === i,
                        'ring-lava/50 rounded-xl ring-1': drag.overIndex.value === i,
                    }"
                >
                    <TvManageRow
                        :channel="c"
                        :first="i === 0"
                        :last="i === channels.length - 1"
                        :busy="busy !== null"
                        :full="full"
                        @toggle="editor.update(c.id, { enabled: !c.enabled })"
                        @up="editor.move(i, i - 1)"
                        @down="editor.move(i, i + 1)"
                        @edit="editing = c"
                        @duplicate="editor.duplicate(c.id)"
                        @regenerate="editor.regenerate(c.id)"
                        @delete="deleting = c"
                    />
                </li>
            </ul>
            <p v-else class="text-dim py-4 text-center text-[13px]">
                No channel yet. Add one of those below, or make your own.
            </p>

            <TvManageTemplates
                v-if="data.templates.length"
                :templates="data.templates"
                :disabled="full || busy !== null"
                @add="editor.addTemplate"
            />
        </template>

        <UiConfirmModal
            :visible="deleting !== null"
            :title="`Delete ${deleting?.name ?? 'the channel'}?`"
            confirm-label="Delete"
            @close="deleting = null"
            @confirm="confirmDelete"
        >
            Its schedule goes with it. No video is touched.
        </UiConfirmModal>
    </div>
</template>
