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
    <div class="glass-panel space-y-3 p-5">
        <div class="flex items-center justify-between gap-3">
            <div>
                <h3 class="text-sm font-semibold text-white">Auto-import on completion</h3>
                <p class="text-dim mt-0.5 text-[11px]">
                    When a torrent completes, its files with these extensions that are not in the
                    library yet are imported as scenes, in place (nothing is copied or moved).
                </p>
            </div>
            <UiToggle v-model="enabled" />
        </div>
        <div :class="enabled ? '' : 'opacity-50'">
            <div class="flex flex-wrap items-center gap-1.5">
                <span
                    v-for="ext in extensions"
                    :key="ext"
                    class="border-border flex items-center gap-1 rounded-full border bg-white/5
                        py-px pr-1 pl-2 font-mono text-[11px] text-white"
                >
                    {{ ext }}
                    <button
                        type="button"
                        class="text-dim hover:text-lava"
                        :aria-label="`Remove ${ext}`"
                        @click="remove(ext)"
                    >
                        <Icon name="heroicons:x-mark" size="11" />
                    </button>
                </span>
                <span v-if="extensions.length === 0" class="text-dim text-[11px]">
                    No extension: nothing is imported.
                </span>
            </div>
            <div class="mt-2 flex flex-wrap items-center gap-2">
                <input
                    v-model="draft"
                    placeholder=".mp4, .mkv"
                    aria-label="Extensions to add"
                    class="border-border bg-surface focus:border-lava/40 w-40 rounded-md border px-2
                        py-1 text-xs text-white outline-none"
                    @keydown.enter.prevent="add"
                />
                <button
                    type="button"
                    class="border-border text-muted hover:border-lava/30 rounded-md border px-2 py-1
                        text-[11px] hover:text-white disabled:opacity-40"
                    :disabled="!draft.trim()"
                    @click="add"
                >
                    Add
                </button>
                <button
                    v-if="defaults.length && !isDefault"
                    type="button"
                    class="text-lava text-[11px] hover:underline"
                    @click="reset"
                >
                    Reset to defaults
                </button>
            </div>
        </div>
    </div>
</template>
