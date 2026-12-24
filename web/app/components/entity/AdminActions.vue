<script setup lang="ts">
import type { EntityDialog, EntityKind } from '~/types/entity';

/** Admin buttons of an actor or studio page: a row, or a dropdown menu on phones. */
const props = defineProps<{
    kind: EntityKind;
    can: Record<EntityDialog, boolean>;
}>();

const emit = defineEmits<{
    open: [dialog: EntityDialog];
}>();

const showMenu = ref(false);

const actions = computed(() =>
    [
        {
            id: 'create' as const,
            icon: 'heroicons:plus',
            label: 'New',
            menuLabel: props.kind === 'actor' ? 'New Actor' : 'New Studio',
        },
        {
            id: 'fetch' as const,
            icon: 'heroicons:cloud-arrow-down',
            label: 'Fetch',
            menuLabel: 'Fetch Metadata',
        },
        { id: 'edit' as const, icon: 'heroicons:pencil', label: 'Edit', menuLabel: 'Edit' },
        {
            id: 'merge' as const,
            icon: 'heroicons:arrows-pointing-in',
            label: 'Merge into...',
            menuLabel: 'Merge into...',
            title: `Merge this ${props.kind} into another one`,
        },
    ].filter((action) => props.can[action.id]),
);

const openFromMenu = (dialog: EntityDialog) => {
    emit('open', dialog);
    showMenu.value = false;
};
</script>

<template>
    <template v-if="actions.length > 0 || can.delete">
        <!-- Desktop: Full admin buttons -->
        <div class="hidden items-center gap-2 sm:flex">
            <button
                v-for="action in actions"
                :key="action.id"
                class="border-border bg-panel hover:border-lava/50 hover:text-lava text-dim flex
                    items-center gap-1 rounded-lg border px-3 py-1.5 text-sm transition-colors"
                :title="action.title"
                @click="emit('open', action.id)"
            >
                <Icon :name="action.icon" size="14" />
                {{ action.label }}
            </button>
            <button
                v-if="can.delete"
                class="border-border bg-panel text-dim flex items-center gap-1 rounded-lg border
                    px-3 py-1.5 text-sm transition-colors hover:border-red-500/50
                    hover:text-red-500"
                @click="emit('open', 'delete')"
            >
                <Icon name="heroicons:trash" size="14" />
                Delete
            </button>
        </div>

        <!-- Mobile: Dropdown menu -->
        <div class="relative sm:hidden">
            <button
                class="border-border bg-panel text-dim flex h-9 w-9 items-center justify-center
                    rounded-lg border transition-colors hover:border-white/20 hover:text-white"
                @click="showMenu = !showMenu"
            >
                <Icon name="heroicons:ellipsis-vertical" size="18" />
            </button>

            <Transition name="fade">
                <div
                    v-if="showMenu"
                    class="border-border bg-surface absolute top-11 right-0 z-20 w-40 rounded-lg
                        border py-1 shadow-xl"
                >
                    <button
                        v-for="action in actions"
                        :key="action.id"
                        class="text-dim flex w-full items-center gap-2 px-3 py-2 text-sm
                            transition-colors hover:bg-white/5 hover:text-white"
                        @click="openFromMenu(action.id)"
                    >
                        <Icon :name="action.icon" size="16" />
                        {{ action.menuLabel }}
                    </button>
                    <template v-if="can.delete">
                        <div class="border-border my-1 border-t" />
                        <button
                            class="flex w-full items-center gap-2 px-3 py-2 text-sm text-red-400
                                transition-colors hover:bg-red-500/10"
                            @click="openFromMenu('delete')"
                        >
                            <Icon name="heroicons:trash" size="16" />
                            Delete
                        </button>
                    </template>
                </div>
            </Transition>

            <!-- Backdrop to close menu -->
            <div v-if="showMenu" class="fixed inset-0 z-10" @click="showMenu = false" />
        </div>
    </template>
</template>

<style scoped>
.fade-enter-active,
.fade-leave-active {
    transition: opacity 0.15s ease;
}
.fade-enter-from,
.fade-leave-to {
    opacity: 0;
}
</style>
