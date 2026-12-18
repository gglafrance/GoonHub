<script setup lang="ts">
// Saves the current search under a name (or renames a saved one). When another saved search has
// the name, offers to overwrite it with the current filters.
import type { TrackerSavedSearch, TrackerSearchState } from '~/types/trackerIndex';

const props = defineProps<{
    visible: boolean;
    /** Rename this one (its filters are kept); null: save the current filters */
    editing: TrackerSavedSearch | null;
    state: TrackerSearchState;
}>();
const emit = defineEmits<{ close: [] }>();

const saved = useTrackerSavedSearches();
const name = ref('');
const isDefault = ref(false);
const saving = ref(false);
const error = ref('');
/** The saved search the name already belongs to (overwrite offered) */
const conflict = ref<TrackerSavedSearch | null>(null);

watch(
    () => props.visible,
    (v) => {
        if (!v) return;
        name.value = props.editing?.name ?? '';
        isDefault.value = props.editing?.is_default ?? false;
        error.value = '';
        conflict.value = null;
    },
);
watch(name, () => (conflict.value = null));

async function submit(overwrite = false) {
    const n = name.value.trim();
    if (!n) return;
    error.value = '';
    const other = saved.byName(n);
    if (!overwrite && other && other.id !== props.editing?.id) {
        conflict.value = other;
        return;
    }
    saving.value = true;
    try {
        if (props.editing && !overwrite) {
            await saved.save(
                { name: n, params: props.editing.params, is_default: isDefault.value },
                props.editing.id,
            );
        } else {
            const params = trackerSavedParams(props.state);
            await saved.save({ name: n, params, is_default: isDefault.value }, other?.id);
        }
        emit('close');
    } catch (e) {
        const err = e as Error & { status?: number };
        if (err.status === 409) {
            await saved.load().catch(() => undefined);
            conflict.value = saved.byName(n) ?? null;
        }
        if (!conflict.value) error.value = err.message || 'Failed to save';
    } finally {
        saving.value = false;
    }
}

const onKey = (e: KeyboardEvent) => {
    if (props.visible && e.key === 'Escape') emit('close');
};
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <form
                class="border-border bg-panel mx-4 w-full max-w-sm space-y-3 rounded-xl border p-5
                    shadow-2xl"
                @submit.prevent="submit(false)"
            >
                <h3 class="text-sm font-semibold text-white">
                    {{ editing ? 'Rename the saved search' : 'Save the current filters' }}
                </h3>
                <label class="text-dim block text-[11px]">
                    Name
                    <input
                        v-model="name"
                        required
                        maxlength="100"
                        class="border-border bg-surface focus:border-lava/40 mt-0.5 w-full
                            rounded-md border px-2.5 py-1.5 text-xs text-white outline-none"
                    />
                </label>
                <label class="flex cursor-pointer items-center gap-2 text-xs text-white/80">
                    <input v-model="isDefault" type="checkbox" class="accent-lava h-3.5 w-3.5" />
                    Use as default when I open the page
                </label>
                <div
                    v-if="conflict"
                    class="space-y-2 rounded-md border border-amber-500/30 bg-amber-500/5 px-2.5
                        py-2 text-[11px] text-amber-400"
                >
                    <p v-if="editing">
                        A saved search named "{{ conflict.name }}" already exists: choose another
                        name.
                    </p>
                    <p v-else>
                        A saved search named "{{ conflict.name }}" already exists. Overwrite it with
                        the current filters?
                    </p>
                    <button
                        v-if="!editing"
                        type="button"
                        class="rounded-md border border-amber-500/40 px-2 py-0.5
                            hover:bg-amber-500/10 disabled:opacity-40"
                        :disabled="saving"
                        @click="submit(true)"
                    >
                        Overwrite
                    </button>
                </div>
                <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
                <div class="flex justify-end gap-2 pt-1">
                    <button
                        type="button"
                        class="border-border rounded-lg border px-3 py-1.5 text-xs text-white
                            hover:bg-white/5"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        type="submit"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs
                            font-semibold text-white disabled:opacity-40"
                        :disabled="saving || !name.trim()"
                    >
                        {{ saving ? 'Saving...' : 'Save' }}
                    </button>
                </div>
            </form>
        </div>
    </Teleport>
</template>
