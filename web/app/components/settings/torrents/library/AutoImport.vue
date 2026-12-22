<script setup lang="ts">
// Auto-import on completion: the files of a completed torrent with these extensions become
// scenes (not linked yet ones only). Extensions as chips, defaults from the library scanner.
const props = defineProps<{ defaults: string[] }>();

const enabled = defineModel<boolean>('enabled', { required: true });
const extensions = defineModel<string[]>('extensions', { required: true });

const draft = ref('');

function add() {
    extensions.value = addExtensions(extensions.value, draft.value);
    draft.value = '';
}

function remove(ext: string) {
    extensions.value = extensions.value.filter((e) => e !== ext);
}

const isDefault = computed(
    () =>
        extensions.value.length === props.defaults.length &&
        props.defaults.every((e) => extensions.value.includes(e)),
);

function reset() {
    extensions.value = [...props.defaults];
}
</script>

<template>
    <SettingsSection title="Auto-import">
        <SettingsSwitch
            v-model="enabled"
            label="Import completed torrents"
            hint="The files of a completed torrent that are not in the library yet become scenes, in place: nothing is copied or moved."
        />
        <SettingsRow
            label="Imported extensions"
            :hint="extensions.length ? '' : 'No extension: nothing is imported.'"
            stack
            :disabled="!enabled"
        >
            <div class="flex flex-wrap items-center gap-2">
                <span
                    v-for="ext in extensions"
                    :key="ext"
                    class="border-border-hover flex h-8 items-center gap-1 rounded-full border
                        bg-white/3 pr-1.5 pl-3 font-mono text-[13px] text-white"
                >
                    {{ ext }}
                    <button
                        type="button"
                        class="text-dim hover:text-lava p-0.5"
                        :aria-label="`Remove ${ext}`"
                        @click="remove(ext)"
                    >
                        <Icon name="heroicons:x-mark" size="14" />
                    </button>
                </span>
                <input
                    v-model="draft"
                    placeholder=".mp4, .mkv"
                    aria-label="Extensions to add"
                    class="settings-input w-36"
                    @keydown.enter.prevent="add"
                />
                <button
                    type="button"
                    class="settings-button"
                    :disabled="!draft.trim()"
                    @click="add"
                >
                    Add
                </button>
                <button
                    v-if="defaults.length && !isDefault"
                    type="button"
                    class="settings-button"
                    @click="reset"
                >
                    Default values
                </button>
            </div>
        </SettingsRow>
    </SettingsSection>
</template>
