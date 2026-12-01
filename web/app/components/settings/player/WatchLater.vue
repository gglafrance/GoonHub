<script setup lang="ts">
import type { WatchLaterAddPosition } from '~/types/watchLater';

// Watch later settings (docs/WATCH_LATER.md), saved with the other settings of the tab
const settingsStore = useSettingsStore();
const watchLater = useWatchLaterStore();

const autoRemove = computed({
    get: () => settingsStore.draft?.watch_later_auto_remove ?? true,
    set: (v: boolean) => {
        if (settingsStore.draft) settingsStore.draft.watch_later_auto_remove = v;
    },
});

const addPosition = computed({
    get: (): WatchLaterAddPosition =>
        settingsStore.draft?.watch_later_add_position === 'top' ? 'top' : 'bottom',
    set: (v: WatchLaterAddPosition) => {
        if (settingsStore.draft) settingsStore.draft.watch_later_add_position = v;
    },
});

const positionOptions: { value: WatchLaterAddPosition; label: string; desc: string }[] = [
    { value: 'bottom', label: 'Bottom', desc: 'New items are played last' },
    { value: 'top', label: 'Top', desc: 'New items are played first' },
];
</script>

<template>
    <div v-if="watchLater.canUse" class="glass-panel p-5">
        <h3 class="mb-5 text-sm font-semibold text-white">Watch Later</h3>
        <div class="space-y-5">
            <div class="flex items-center justify-between gap-4">
                <div>
                    <div class="text-sm text-white">Remove Once Watched</div>
                    <div class="text-dim text-xs">
                        A scene leaves the queue when you watch it to the end (a marker, when it
                        plays to its end). Off, it stays and is marked watched until you clear the
                        watched items
                    </div>
                </div>
                <UiToggle v-model="autoRemove" />
            </div>

            <div>
                <div class="mb-2">
                    <div class="text-sm text-white">Add New Items At</div>
                    <div class="text-dim text-xs">Where the scenes and markers you add go</div>
                </div>
                <div class="flex gap-2">
                    <button
                        v-for="opt in positionOptions"
                        :key="opt.value"
                        class="rounded-lg border px-3 py-1.5 text-xs font-medium transition-all"
                        :class="
                            addPosition === opt.value
                                ? 'border-lava/40 bg-lava/10 text-lava'
                                : 'border-border bg-void/50 text-dim hover:text-white'
                        "
                        :title="opt.desc"
                        @click="addPosition = opt.value"
                    >
                        {{ opt.label }}
                    </button>
                </div>
            </div>
        </div>
    </div>
</template>
