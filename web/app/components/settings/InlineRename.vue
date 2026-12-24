<script setup lang="ts" generic="T extends { name: string }">
// Inline rename in the Tags and Marker labels lists of the settings: click the name (or the
// pencil) to edit, Enter saves, Escape cancels. A name already used offers to merge into its owner.
const props = defineProps<{
    name: string;
    /** What is renamed, in the texts */
    noun: 'tag' | 'label';
    maxlength?: number;
    /** Saves the name. A name already used is an entity conflict (see getEntityConflict). */
    rename: (name: string) => Promise<T>;
}>();

const emit = defineEmits<{
    renamed: [saved: T];
    mergeInto: [target: T];
}>();

const editing = ref(false);
const value = ref('');
const saving = ref(false);
const error = ref('');
const conflict = shallowRef<T | null>(null);
const input = ref<HTMLInputElement | null>(null);

async function start() {
    value.value = props.name;
    error.value = '';
    conflict.value = null;
    editing.value = true;
    await nextTick();
    input.value?.focus();
    input.value?.select();
}

function cancel() {
    editing.value = false;
    error.value = '';
    conflict.value = null;
}

async function save() {
    if (saving.value) return;
    const check = checkTagRename(value.value, props.name);
    if (check.kind === 'unchanged') return cancel();
    if (check.kind === 'invalid') {
        error.value =
            props.noun === 'label'
                ? check.error.replace('Tag', 'Label').replace('tag', 'label')
                : check.error;
        conflict.value = null;
        return;
    }
    saving.value = true;
    error.value = '';
    conflict.value = null;
    try {
        const saved = await props.rename(check.name);
        editing.value = false;
        emit('renamed', saved);
    } catch (e: unknown) {
        const c = getEntityConflict<T>(e);
        conflict.value = c ? c.existing : null;
        error.value =
            c?.error || (e instanceof Error ? e.message : `Failed to rename the ${props.noun}`);
        await nextTick();
        input.value?.focus();
    } finally {
        saving.value = false;
    }
}

// leaving the field closes it only when there is nothing to keep (a change or a message)
function onBlur() {
    if (!saving.value && !error.value && value.value.trim() === props.name) cancel();
}

function mergeInto() {
    if (!conflict.value) return;
    const target = conflict.value;
    cancel();
    emit('mergeInto', target);
}
</script>

<template>
    <div class="min-w-0 flex-1">
        <div v-if="!editing" class="flex min-w-0 items-center gap-1.5">
            <button
                class="min-w-0 truncate text-left text-[13px] whitespace-pre text-white
                    hover:text-white/80"
                :title="`Rename ${noun}`"
                @click="start"
            >
                {{ name }}
            </button>
            <button
                class="text-dim flex shrink-0 items-center opacity-0 transition-all
                    group-hover:opacity-100 hover:text-white"
                :title="`Rename ${noun}`"
                :aria-label="`Rename ${name}`"
                @click="start"
            >
                <Icon name="heroicons:pencil" size="14" />
            </button>
        </div>
        <div v-else>
            <div class="flex items-center gap-2">
                <input
                    ref="input"
                    v-model="value"
                    type="text"
                    :maxlength="maxlength"
                    :disabled="saving"
                    :aria-label="`New name for ${name}`"
                    class="settings-input w-full"
                    :class="error ? 'border-lava/50' : 'border-border focus:border-lava/40'"
                    @keydown.enter.prevent="save"
                    @keydown.esc.prevent="cancel"
                    @blur="onBlur"
                />
                <LoadingSpinner v-if="saving" size="sm" />
            </div>
            <div v-if="error" class="mt-1 flex flex-wrap items-center gap-2">
                <span class="text-lava text-[13px]">{{ error }}</span>
                <button
                    v-if="conflict"
                    class="settings-button-danger"
                    @mousedown.prevent
                    @click="mergeInto"
                >
                    <Icon name="heroicons:arrows-pointing-in" size="14" />
                    Merge into "{{ conflict.name }}"
                </button>
            </div>
        </div>
    </div>
</template>
