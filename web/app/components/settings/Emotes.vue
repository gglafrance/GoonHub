<script setup lang="ts">
import type { Emote } from '~/types/together';

// Settings > Emotes (emotes:manage): server custom emotes of the Goon2gether chat. Upload,
// rename, delete (with confirmation: the image file is removed).
const { renameEmote, deleteEmote } = useApiTogether();
const { emotes, load } = useTogetherEmotes();
const { message, error, setMessage, setError } = useSettingsMessage();

const loading = ref(true);
const query = ref('');
const deleting = ref<Emote | null>(null);

onMounted(async () => {
    await load(true);
    loading.value = false;
});

const filtered = computed(() => {
    const q = query.value.trim().toLowerCase();
    const list = [...emotes.value].sort((a, b) => a.name.localeCompare(b.name));
    return q ? list.filter((e) => e.name.toLowerCase().includes(q)) : list;
});

const onUploaded = async (emote: Emote) => {
    setMessage(`Emote :${emote.name}: added`);
    await load(true);
};

const onRename = async (emote: Emote, name: string) => {
    try {
        await renameEmote(emote.id, name);
        setMessage(`Renamed to :${name}:`);
        await load(true);
    } catch (e: unknown) {
        setError(e, 'Failed to rename the emote');
    }
};

const confirmDelete = async () => {
    const emote = deleting.value;
    deleting.value = null;
    if (!emote) return;
    try {
        await deleteEmote(emote.id);
        setMessage(`Emote :${emote.name}: deleted`);
        await load(true);
    } catch (e: unknown) {
        setError(e, 'Failed to delete the emote');
    }
};
</script>

<template>
    <div class="space-y-9">
        <div v-if="message || error" class="space-y-3">
            <SettingsNotice v-if="message" tone="success" :message="message" />
            <SettingsNotice v-if="error" tone="error" :message="error" />
        </div>

        <SettingsSection title="New emote">
            <template #description>
                Type <span class="font-mono text-white/80">:name:</span> in a chat message to use
                it.
            </template>
            <SettingsEmotesUploadForm
                class="p-4 sm:p-5"
                @uploaded="onUploaded"
                @error="setError($event)"
            />
        </SettingsSection>

        <SettingsSection
            title="Server emotes"
            :description="`${emotes.length} emote${emotes.length === 1 ? '' : 's'}`"
        >
            <template v-if="emotes.length" #actions>
                <input
                    v-model="query"
                    type="text"
                    placeholder="Filter"
                    aria-label="Filter the emotes"
                    class="settings-input w-44"
                />
            </template>
            <div v-if="loading" class="flex justify-center py-8">
                <LoadingSpinner />
            </div>
            <p v-else-if="filtered.length === 0" class="text-dim px-5 py-8 text-center text-[13px]">
                {{ emotes.length ? 'No emote matches.' : 'No emote yet.' }}
            </p>
            <template v-else>
                <SettingsEmotesRow
                    v-for="e in filtered"
                    :key="e.id"
                    :emote="e"
                    @rename="onRename(e, $event)"
                    @delete="deleting = e"
                />
            </template>
        </SettingsSection>

        <UiConfirmModal
            :visible="!!deleting"
            title="Delete this emote?"
            confirm-label="Delete"
            @close="deleting = null"
            @confirm="confirmDelete"
        >
            <p>
                <span class="font-mono text-white">:{{ deleting?.name }}:</span> is removed from the
                server and its image deleted. Old messages show the text instead.
            </p>
        </UiConfirmModal>
    </div>
</template>
