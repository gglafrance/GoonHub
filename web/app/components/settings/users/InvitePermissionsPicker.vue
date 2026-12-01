<script setup lang="ts">
import type { InvitePermission, InvitePermissionOption } from '~/types/invites';
import type { PermissionChoice } from '~/types/permissions';

// Permission overrides of a new invite (invites:grant_permissions): allow only what the
// inviter holds, deny anything. Collapsed by default.
const props = defineProps<{
    options: InvitePermissionOption[];
}>();

const model = defineModel<InvitePermission[]>({ required: true });

const open = ref(false);

const groups = computed(() => {
    const out = new Map<string, InvitePermissionOption[]>();
    for (const p of props.options) {
        const list = out.get(p.group) ?? [];
        list.push(p);
        out.set(p.group, list);
    }
    return [...out.entries()];
});

const choiceOf = (name: string): PermissionChoice =>
    model.value.find((p) => p.permission === name)?.effect ?? 'inherit';

const setChoice = (opt: InvitePermissionOption, choice: PermissionChoice) => {
    if (choice === 'allow' && !opt.can_allow) return;
    const rest = model.value.filter((p) => p.permission !== opt.name);
    model.value = choice === 'inherit' ? rest : [...rest, { permission: opt.name, effect: choice }];
};
</script>

<template>
    <div class="border-border rounded-lg border">
        <button
            type="button"
            class="flex w-full items-center justify-between px-3 py-2 text-left text-[11px]"
            @click="open = !open"
        >
            <span class="text-muted">
                Permission overrides
                <span v-if="model.length > 0" class="text-white">({{ model.length }})</span>
            </span>
            <Icon
                :name="open ? 'heroicons:chevron-up' : 'heroicons:chevron-down'"
                size="12"
                class="text-dim"
            />
        </button>
        <div
            v-if="open"
            class="border-border max-h-64 space-y-3 overflow-y-auto border-t px-3 py-2"
        >
            <p class="text-dim text-[10px]">
                On top of the role. You can only allow permissions you have yourself.
            </p>
            <div v-for="[group, perms] in groups" :key="group">
                <div class="text-dim mb-1 text-[10px] font-medium tracking-wider uppercase">
                    {{ group }}
                </div>
                <div
                    v-for="perm in perms"
                    :key="perm.name"
                    class="flex items-center justify-between gap-3 py-1"
                >
                    <div class="min-w-0">
                        <div class="truncate font-mono text-[11px] text-white">{{ perm.name }}</div>
                        <div class="text-dim truncate text-[10px]">
                            {{
                                perm.can_allow ? perm.description : 'Deny only: you do not have it'
                            }}
                        </div>
                    </div>
                    <SettingsUsersTriState
                        :model-value="choiceOf(perm.name)"
                        inherit-label="Role"
                        @update:model-value="setChoice(perm, $event)"
                    />
                </div>
            </div>
        </div>
    </div>
</template>
