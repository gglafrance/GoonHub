<script setup lang="ts">
import type {
    CatalogPermission,
    EffectivePermission,
    PermissionChoice,
    PermissionSetting,
} from '~/types/permissions';

// Permissions grouped by catalog group: a tri-state setting per permission and its effective
// result with the source. Used by the role editor and the per-user overrides.
const props = defineProps<{
    catalog: CatalogPermission[];
    settings: PermissionSetting[];
    effective: EffectivePermission[];
    readonly?: boolean;
    // Superuser role: everything granted, nothing can be set
    superuser?: boolean;
    inheritLabel?: string;
}>();

const emit = defineEmits<{
    change: [permissionId: number, choice: PermissionChoice];
}>();

const effectiveMap = computed(() => effectiveByName(props.effective));

const effectiveOf = (name: string): EffectivePermission | null => {
    if (props.superuser) return { name, granted: true, source: 'superuser' };
    return effectiveMap.value.get(name) ?? null;
};

const groups = computed(() =>
    groupPermissions(props.catalog).map((g) => ({
        group: g.group,
        rows: g.permissions.map((perm) => ({ perm, effective: effectiveOf(perm.name) })),
    })),
);
</script>

<template>
    <div class="space-y-4">
        <div v-for="group in groups" :key="group.group">
            <div class="mb-2 text-[13px] font-semibold text-white capitalize">
                {{ group.group }}
            </div>
            <div class="border-border divide-border divide-y rounded-lg border">
                <div
                    v-for="{ perm, effective: eff } in group.rows"
                    :key="perm.id"
                    class="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-3 py-2"
                >
                    <div class="min-w-0 flex-1 basis-56">
                        <div class="text-[13px] text-white">
                            {{ perm.description || perm.name }}
                        </div>
                        <div class="text-dim font-mono text-xs break-all">{{ perm.name }}</div>
                    </div>
                    <SettingsUsersTriState
                        :model-value="superuser ? 'inherit' : choiceOf(settings, perm.id)"
                        :disabled="readonly || superuser"
                        :inherit-label="inheritLabel"
                        @update:model-value="emit('change', perm.id, $event)"
                    />
                    <div class="flex w-40 shrink-0 items-center gap-1.5 text-[13px]">
                        <template v-if="eff">
                            <Icon
                                :name="
                                    eff.granted ? 'heroicons:check-circle' : 'heroicons:no-symbol'
                                "
                                class="h-3.5 w-3.5 shrink-0"
                                :class="eff.granted ? 'text-emerald' : 'text-dim'"
                            />
                            <span :class="eff.granted ? 'text-white' : 'text-dim'">
                                {{ eff.granted ? 'Granted' : 'Refused' }}
                            </span>
                            <span class="text-dim truncate" :title="eff.source">
                                {{ describeSource(eff.source) }}
                            </span>
                        </template>
                        <span v-else class="text-dim">-</span>
                    </div>
                </div>
            </div>
        </div>
    </div>
</template>
