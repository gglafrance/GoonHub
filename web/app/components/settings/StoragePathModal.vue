<script setup lang="ts">
import type { StoragePath, ValidatePathResponse } from '~/types/storage';

const props = defineProps<{
    visible: boolean;
    storagePath: StoragePath | null;
}>();

const emit = defineEmits<{
    close: [];
    saved: [];
}>();

const { createStoragePath, updateStoragePath, validateStoragePath } = useApi();

const name = ref('');
const path = ref('');
const isDefault = ref(false);
const readOnly = ref(false);
const loading = ref(false);
const validating = ref(false);
const error = ref('');
const validation = ref<ValidatePathResponse | null>(null);

const isEdit = computed(() => props.storagePath !== null);

watch(
    () => props.visible,
    (visible) => {
        if (visible) {
            if (props.storagePath) {
                name.value = props.storagePath.name;
                path.value = props.storagePath.path;
                isDefault.value = props.storagePath.is_default;
                readOnly.value = props.storagePath.read_only;
            } else {
                name.value = '';
                path.value = '';
                isDefault.value = false;
                readOnly.value = false;
            }
            error.value = '';
            validation.value = null;
        }
    },
);

const handleValidate = async () => {
    if (!path.value) return;

    validating.value = true;
    validation.value = null;
    try {
        validation.value = await validateStoragePath(path.value);
    } catch (e: unknown) {
        validation.value = {
            valid: false,
            message: e instanceof Error ? e.message : 'Validation failed',
        };
    } finally {
        validating.value = false;
    }
};

const handleSubmit = async () => {
    error.value = '';
    loading.value = true;
    try {
        if (isEdit.value && props.storagePath) {
            await updateStoragePath(
                props.storagePath.id,
                name.value,
                path.value,
                isDefault.value,
                readOnly.value,
            );
        } else {
            await createStoragePath(name.value, path.value, isDefault.value, readOnly.value);
        }
        emit('saved');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to save the folder';
    } finally {
        loading.value = false;
    }
};

const handleClose = () => {
    error.value = '';
    validation.value = null;
    emit('close');
};
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70
                p-4"
            @click.self="handleClose"
        >
            <div
                class="settings-panel border-border max-h-full w-full max-w-md overflow-y-auto
                    border p-6"
            >
                <h3 class="mb-4 text-[15px] font-semibold text-white">
                    {{ isEdit ? 'Edit folder' : 'Add a folder' }}
                </h3>
                <SettingsNotice v-if="error" tone="error" :message="error" class="mb-4" />
                <form class="space-y-4" @submit.prevent="handleSubmit">
                    <div>
                        <label class="mb-1.5 block text-[13px] font-medium text-white">
                            Name
                        </label>
                        <input
                            v-model="name"
                            type="text"
                            class="settings-input w-full"
                            placeholder="NAS movies"
                        />
                    </div>
                    <div>
                        <label class="mb-1.5 block text-[13px] font-medium text-white">
                            Path
                        </label>
                        <div class="flex gap-2">
                            <input
                                v-model="path"
                                type="text"
                                class="settings-input w-full font-mono"
                                placeholder="/app/external/movies"
                            />
                            <button
                                type="button"
                                :disabled="validating || !path"
                                class="settings-button"
                                @click="handleValidate"
                            >
                                {{ validating ? 'Checking...' : 'Check' }}
                            </button>
                        </div>
                        <div
                            v-if="validation"
                            class="mt-2 rounded-lg px-3 py-2 text-[13px]"
                            :class="
                                validation.valid
                                    ? 'border-emerald/20 bg-emerald/5 text-emerald border'
                                    : 'border-lava/20 bg-lava/5 text-lava border'
                            "
                        >
                            {{ validation.message }}
                        </div>
                    </div>
                    <div>
                        <label class="flex cursor-pointer items-center gap-2">
                            <input
                                v-model="isDefault"
                                type="checkbox"
                                class="accent-lava h-4 w-4 rounded"
                            />
                            <span class="text-[13px] text-white">Default folder</span>
                        </label>
                        <p class="text-dim mt-1 pl-6 text-[13px]">
                            Uploaded videos are stored in the default folder.
                        </p>
                    </div>
                    <div class="border-border rounded-lg border px-3 py-2.5">
                        <div class="flex items-center justify-between gap-3">
                            <div class="flex items-center gap-1.5">
                                <Icon name="heroicons:lock-closed" size="15" class="text-dim" />
                                <span class="text-[13px] text-white">Read-only</span>
                            </div>
                            <UiToggle v-model="readOnly" />
                        </div>
                        <p class="text-dim mt-1 text-[13px]">
                            GoonHub never deletes, moves, renames or writes files here. A scene
                            deleted permanently only leaves GoonHub, and the next scan adds it back.
                        </p>
                    </div>
                    <div class="flex justify-end gap-2 pt-2">
                        <button
                            type="button"
                            class="settings-button border-transparent"
                            @click="handleClose"
                        >
                            Cancel
                        </button>
                        <button
                            type="submit"
                            :disabled="loading || !name || !path"
                            class="settings-button-primary"
                        >
                            {{ loading ? 'Saving...' : isEdit ? 'Save' : 'Add' }}
                        </button>
                    </div>
                </form>
            </div>
        </div>
    </Teleport>
</template>
