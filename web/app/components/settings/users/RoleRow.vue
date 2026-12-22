<script setup lang="ts">
import type { RoleSummary } from '~/types/permissions';

defineProps<{
    role: RoleSummary;
    parents: string[];
    editable: boolean;
}>();

defineEmits<{
    edit: [];
    permissions: [];
    delete: [];
}>();
</script>

<template>
    <div class="flex flex-wrap items-center gap-x-6 gap-y-3 px-4 py-3.5 sm:px-5">
        <div class="min-w-0 flex-1 basis-64">
            <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
                <span
                    class="inline-block rounded-md border px-1.5 py-px text-xs font-medium"
                    :class="roleBadgeClass(role)"
                >
                    {{ role.name }}
                </span>
                <span class="text-dim text-[13px]">
                    {{ role.user_count }} {{ role.user_count === 1 ? 'user' : 'users'
                    }}<template v-if="role.is_superuser">, has every permission</template
                    ><template v-if="role.is_system">, built in</template>
                </span>
            </div>
            <p v-if="role.description" class="mt-1 text-[13px] text-white/80">
                {{ role.description }}
            </p>
            <p v-if="parents.length > 0" class="text-dim mt-0.5 text-[13px]">
                Inherits from <span class="text-white/80">{{ parents.join(', ') }}</span>
            </p>
        </div>
        <div class="flex shrink-0 gap-1.5">
            <button type="button" class="settings-button h-8 px-2.5" @click="$emit('permissions')">
                Permissions
            </button>
            <template v-if="editable">
                <button type="button" class="settings-button h-8 px-2.5" @click="$emit('edit')">
                    Edit
                </button>
                <button
                    v-if="!role.is_system"
                    type="button"
                    class="settings-button-danger h-8 px-2.5"
                    @click="$emit('delete')"
                >
                    Delete
                </button>
            </template>
        </div>
    </div>
</template>
