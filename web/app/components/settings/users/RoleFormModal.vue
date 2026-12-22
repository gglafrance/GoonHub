<script setup lang="ts">
import type { RoleSummary } from '~/types/permissions';

// Create a role (role null) or edit its name, description and parents.
const props = defineProps<{
    visible: boolean;
    role: RoleSummary | null;
    roles: RoleSummary[];
}>();

const emit = defineEmits<{
    close: [];
    saved: [];
}>();

const { createRole, updateRole } = useApiAdmin();

const name = ref('');
const description = ref('');
const parentIds = ref<number[]>([]);
const loading = ref(false);
const error = ref('');

const editing = computed(() => props.role !== null);
// The superuser role cannot be renamed
const nameLocked = computed(() => !!props.role?.is_superuser);
const candidates = computed(() => parentCandidates(props.roles, props.role?.id ?? null));
const nameValid = computed(() => isValidRoleName(name.value.trim()));

watch(
    () => props.visible,
    (visible) => {
        if (!visible) return;
        error.value = '';
        name.value = props.role?.name ?? '';
        description.value = props.role?.description ?? '';
        parentIds.value = [...(props.role?.parent_ids ?? [])];
    },
    { immediate: true },
);

const handleSubmit = async () => {
    error.value = '';
    loading.value = true;
    // Parents that are no longer candidates (deleted meanwhile) are dropped
    const allowed = new Set(candidates.value.map((r) => r.id));
    const input = {
        name: name.value.trim(),
        description: description.value.trim(),
        parent_ids: parentIds.value.filter((id) => allowed.has(id)),
    };
    try {
        if (props.role) await updateRole(props.role.id, input);
        else await createRole(input);
        emit('saved');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to save the role';
    } finally {
        loading.value = false;
    }
};

const inputClass = 'settings-input w-full';
const labelClass = 'mb-1.5 block text-[13px] text-white/80';
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="emit('close')"
        >
            <div class="border-border bg-panel w-full max-w-md rounded-xl border p-5 shadow-2xl">
                <h3 class="mb-4 text-base font-semibold text-white">
                    {{ editing ? `Edit role ${role?.name}` : 'Create a role' }}
                </h3>
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />
                <form class="space-y-3" @submit.prevent="handleSubmit">
                    <div>
                        <label :class="labelClass">Name</label>
                        <input
                            v-model="name"
                            type="text"
                            :disabled="nameLocked"
                            :class="inputClass"
                            placeholder="e.g. viewer"
                        />
                        <p v-if="nameLocked" class="text-dim mt-1 text-[13px]">
                            The superuser role cannot be renamed.
                        </p>
                        <p v-else-if="name && !nameValid" class="text-lava/80 mt-1 text-[13px]">
                            2 to 50 characters: lowercase letters, digits, "-" and "_", starting
                            with a letter or digit.
                        </p>
                    </div>
                    <div>
                        <label :class="labelClass">Description</label>
                        <input v-model="description" type="text" :class="inputClass" />
                    </div>
                    <div>
                        <label :class="labelClass">Parent roles</label>
                        <SettingsUsersParentPicker v-model="parentIds" :candidates="candidates" />
                        <p class="text-dim mt-1 text-[13px]">
                            The role inherits its parents' permissions; a deny from any parent wins.
                        </p>
                    </div>
                    <div class="flex justify-end gap-2 pt-2">
                        <button type="button" class="settings-button" @click="emit('close')">
                            Cancel
                        </button>
                        <button
                            type="submit"
                            :disabled="loading || !name.trim()"
                            class="settings-button-primary"
                        >
                            {{ editing ? 'Save' : 'Create' }}
                        </button>
                    </div>
                </form>
            </div>
        </div>
    </Teleport>
</template>
