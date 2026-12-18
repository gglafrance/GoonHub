<script setup lang="ts">
// Note of a wishlist item, edited in place: a click edits, Enter or leaving the field saves,
// Escape cancels (500 characters at most).
const props = defineProps<{ id: number; note: string }>();
const emit = defineEmits<{ saved: [note: string] }>();

const api = useApiTrackerIndex();
const editing = ref(false);
const text = ref('');
const saving = ref(false);
const error = ref('');
const input = ref<HTMLInputElement | null>(null);
let cancelled = false;

async function edit() {
    text.value = props.note;
    error.value = '';
    cancelled = false;
    editing.value = true;
    await nextTick();
    input.value?.focus();
}

function cancel() {
    cancelled = true;
    editing.value = false;
}

async function save() {
    if (cancelled || !editing.value) return;
    const note = text.value.trim();
    editing.value = false;
    if (note === props.note) return;
    saving.value = true;
    try {
        await api.updateWishlistNote(props.id, note);
        emit('saved', note);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the note';
    } finally {
        saving.value = false;
    }
}
</script>

<template>
    <div class="min-w-0 text-[11px]" @click.stop>
        <input
            v-if="editing"
            ref="input"
            v-model="text"
            maxlength="500"
            placeholder="A note (Enter to save, Escape to cancel)"
            class="border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2 py-1
                text-white outline-none"
            @keydown.enter.prevent="save"
            @keydown.esc.prevent="cancel"
            @blur="save"
        />
        <button
            v-else
            type="button"
            class="max-w-full truncate text-left hover:text-white"
            :class="note ? 'text-white/75' : 'text-dim italic'"
            :title="note ? 'Edit the note' : 'Add a note'"
            @click="edit"
        >
            <Icon name="heroicons:pencil-square" size="11" class="-mt-px mr-1 inline" />
            {{ saving ? 'Saving...' : note || 'Add a note' }}
        </button>
        <p v-if="error" class="text-lava mt-0.5">{{ error }}</p>
    </div>
</template>
