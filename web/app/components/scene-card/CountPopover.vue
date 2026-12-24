<script setup lang="ts">
// Icon and count shown on a scene card; hovering opens a list of links (default slot)
defineProps<{
    icon: string;
    count: number;
    badge?: boolean;
    /** Size limits of the popover */
    popoverClass: string;
}>();

// In the card template preview, links must not navigate away from the editor
const { blockInPreview } = useSceneCardPreview();

const showPopover = ref(false);
const trigger = ref<HTMLElement | null>(null);
const popoverStyle = ref<Record<string, string>>({});
let hideTimeout: ReturnType<typeof setTimeout> | null = null;

function updatePosition() {
    if (!trigger.value) return;
    const rect = trigger.value.getBoundingClientRect();
    popoverStyle.value = {
        top: `${rect.bottom + 4}px`,
        left: `${rect.left}px`,
    };
}

function onTriggerEnter() {
    if (hideTimeout) {
        clearTimeout(hideTimeout);
        hideTimeout = null;
    }
    updatePosition();
    showPopover.value = true;
}

function onTriggerLeave() {
    hideTimeout = setTimeout(() => {
        showPopover.value = false;
    }, 100);
}

function onPopoverEnter() {
    if (hideTimeout) {
        clearTimeout(hideTimeout);
        hideTimeout = null;
    }
}

function onPopoverLeave() {
    showPopover.value = false;
}
</script>

<template>
    <div
        ref="trigger"
        class="relative inline-flex items-center"
        @mouseenter="onTriggerEnter"
        @mouseleave="onTriggerLeave"
    >
        <button
            class="flex items-center gap-0.5 transition-colors"
            :class="
                badge
                    ? `bg-void/90 hover:bg-void rounded px-1.5 py-0.5 font-mono text-[10px]
                        font-medium text-white backdrop-blur-sm`
                    : 'text-dim hover:text-lava text-[10px]'
            "
            @click.stop.prevent
        >
            <Icon :name="icon" :size="badge ? '14' : '11'" />
            <span>{{ count }}</span>
        </button>

        <Teleport to="body">
            <Transition
                enter-active-class="transition-opacity duration-100"
                enter-from-class="opacity-0"
                leave-active-class="transition-opacity duration-75"
                leave-to-class="opacity-0"
            >
                <div
                    v-if="showPopover"
                    class="bg-surface border-border fixed z-50 overflow-y-auto rounded-lg border
                        p-1.5 shadow-lg backdrop-blur-md"
                    :class="popoverClass"
                    :style="popoverStyle"
                    @mouseenter="onPopoverEnter"
                    @mouseleave="onPopoverLeave"
                    @click.capture="blockInPreview"
                >
                    <slot />
                </div>
            </Transition>
        </Teleport>
    </div>
</template>
