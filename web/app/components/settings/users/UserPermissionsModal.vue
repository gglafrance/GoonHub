<script setup lang="ts">
import type { AdminUser } from '~/types/admin';
import type {
    CatalogPermission,
    EffectivePermission,
    PermissionChoice,
    PermissionSetting,
    RoleSummary,
} from '~/types/permissions';

// Per-user permission overrides: Role (no override) / Allow / Deny, with the effective result.
const props = defineProps<{
    visible: boolean;
    user: AdminUser | null;
    role: RoleSummary | null;
    catalog: CatalogPermission[];
}>();

const emit = defineEmits<{
    close: [];
    saved: [];
}>();

const { fetchUserPermissions, setUserPermissions } = useApiAdmin();

const loading = ref(false);
const saving = ref(false);
const error = ref('');
const savedNote = ref(false);
const saved = ref<PermissionSetting[]>([]);
const draft = ref<PermissionSetting[]>([]);
const effective = ref<EffectivePermission[]>([]);
const roleName = ref('');

const superuser = computed(() => !!props.role?.is_superuser);
const dirty = computed(() => !sameSettings(saved.value, draft.value));

const load = async () => {
    if (!props.user) return;
    loading.value = true;
    error.value = '';
    try {
        const data = await fetchUserPermissions(props.user.id);
        saved.value = sortSettings(data?.overrides ?? []);
        draft.value = saved.value;
        effective.value = data?.effective ?? [];
        roleName.value = data?.role ?? props.user.role;
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load the permissions';
    } finally {
        loading.value = false;
    }
};

watch(
    () => props.visible,
    (visible) => {
        savedNote.value = false;
        if (visible) load();
    },
    { immediate: true },
);

const handleChange = (permissionId: number, choice: PermissionChoice) => {
    draft.value = withChoice(draft.value, permissionId, choice);
    savedNote.value = false;
};

const handleSave = async () => {
    if (!props.user) return;
    saving.value = true;
    error.value = '';
    try {
        await setUserPermissions(props.user.id, draft.value);
        await load();
        savedNote.value = true;
        emit('saved');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to save the permissions';
    } finally {
        saving.value = false;
    }
};

const handleClose = () => {
    error.value = '';
    emit('close');
};
</script>

<template>
    <Teleport to="body">
        <div
            v-if="visible"
            class="settings-page fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4
                backdrop-blur-sm"
            @click.self="handleClose"
        >
            <div
                class="border-border bg-panel flex max-h-[90vh] w-full max-w-2xl flex-col rounded-xl
                    border shadow-2xl"
            >
                <div class="border-border border-b px-5 py-4">
                    <h3 class="text-base font-semibold text-white">
                        Permissions of {{ user?.username }}
                    </h3>
                    <p class="text-dim mt-1 text-[13px]">
                        Role <span class="text-white">{{ roleName || user?.role }}</span
                        >. An override replaces the role's value for this user only.
                    </p>
                </div>
                <div class="flex-1 space-y-3 overflow-y-auto px-5 py-4">
                    <SettingsNotice v-if="error" tone="error" :message="error" />
                    <SettingsNotice v-if="superuser" tone="info"
                        >This user's role is a superuser role: every permission is granted and
                        overrides have no effect.</SettingsNotice
                    >
                    <div v-if="loading && effective.length === 0" class="text-dim py-6 text-[13px]">
                        Loading…
                    </div>
                    <SettingsUsersPermissionMatrix
                        v-else
                        :catalog="catalog"
                        :settings="draft"
                        :effective="effective"
                        :superuser="superuser"
                        :readonly="saving"
                        inherit-label="Role"
                        @change="handleChange"
                    />
                </div>
                <div class="border-border flex items-center justify-end gap-2 border-t px-5 py-3">
                    <span v-if="savedNote && !dirty" class="text-emerald mr-auto text-[13px]">
                        Saved
                    </span>
                    <span v-else-if="dirty" class="text-dim mr-auto text-[13px]">
                        Unsaved changes
                    </span>
                    <button type="button" class="settings-button" @click="handleClose">
                        Close
                    </button>
                    <button
                        v-if="!superuser"
                        type="button"
                        :disabled="saving || !dirty"
                        class="settings-button-primary"
                        @click="handleSave"
                    >
                        Save
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
