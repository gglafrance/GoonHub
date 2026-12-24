<script setup lang="ts">
// The editor's inspector: the settings of the selection (block, section, tab, name/bio/images)
// or the block palette. A side panel on large screens, a bottom sheet on phones (opened by a
// selection, above the tab bar).
const editor = useProfileEditorContext();

const wide = ref(true);
let mql: MediaQueryList | null = null;
const onChange = () => (wide.value = !!mql?.matches);
onMounted(() => {
    mql = window.matchMedia('(min-width: 1024px)');
    onChange();
    mql.addEventListener('change', onChange);
});
onBeforeUnmount(() => mql?.removeEventListener('change', onChange));

const sheetOpen = computed(
    () => !wide.value && !!editor.selection.value && editor.viewAs.value === 'self',
);
</script>

<template>
    <aside
        v-if="wide"
        class="glass-panel sticky top-[calc(var(--app-header-h)+4rem)]
            max-h-[calc(100vh-var(--app-header-h)-5rem)] overflow-y-auto p-3"
        aria-label="Inspector"
    >
        <ProfileEditorInspectorBody />
    </aside>
    <template v-else>
        <button
            v-if="
                !editor.selection.value && editor.viewAs.value === 'self' && editor.can.value.layout
            "
            type="button"
            class="bg-lava shadow-lava/30 fixed right-4 bottom-[calc(var(--app-bottom-nav-h)+1rem)]
                z-40 flex h-12 w-12 items-center justify-center rounded-full text-white shadow-lg"
            aria-label="Add a block"
            @click="editor.select({ kind: 'palette', target: null })"
        >
            <Icon name="heroicons:plus" size="22" />
        </button>
        <Teleport to="body">
            <Transition
                enter-active-class="transition duration-200 ease-out"
                enter-from-class="translate-y-full"
                leave-active-class="transition duration-150 ease-in"
                leave-to-class="translate-y-full"
            >
                <div
                    v-if="sheetOpen"
                    class="border-border bg-surface fixed inset-x-0 bottom-[var(--app-bottom-nav-h)]
                        z-[45] flex max-h-[70vh] flex-col rounded-t-2xl border-t shadow-2xl
                        shadow-black"
                    role="dialog"
                    aria-label="Inspector"
                >
                    <div class="flex justify-center pt-2.5 pb-1.5">
                        <div class="h-1 w-10 rounded-full bg-white/20" />
                    </div>
                    <div class="min-h-0 overflow-y-auto px-4 pb-4">
                        <ProfileEditorInspectorBody />
                    </div>
                </div>
            </Transition>
        </Teleport>
    </template>
</template>
