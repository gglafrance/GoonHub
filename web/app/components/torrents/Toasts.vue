<script setup lang="ts">
// Toasts of the torrent live events (stores/torrentToasts.ts), bottom left so that they never
// cover the message toasts.
import type { TorrentToast } from '~/utils/torrentHealth';

const store = useTorrentToastsStore();

const ICONS: Record<TorrentToast['kind'], string> = {
    completed: 'heroicons:check-circle',
    imported: 'heroicons:film',
    error: 'heroicons:exclamation-triangle',
    disk_guard: 'heroicons:circle-stack',
};
const TONES: Record<TorrentToast['kind'], string> = {
    completed: 'text-emerald',
    imported: 'text-lava',
    error: 'text-red-400',
    disk_guard: 'text-amber-400',
};
</script>

<template>
    <Teleport to="body">
        <div
            class="pointer-events-none fixed bottom-[calc(1rem+var(--app-bottom-clear,0px))] left-4
                z-[60] flex w-72 flex-col gap-2"
            aria-live="polite"
        >
            <TransitionGroup
                enter-from-class="translate-y-2 opacity-0"
                leave-to-class="opacity-0"
                enter-active-class="transition duration-200"
                leave-active-class="transition duration-200"
            >
                <NuxtLink
                    v-for="t in store.toasts"
                    :key="t.id"
                    :to="t.to ?? '/torrents'"
                    class="border-border bg-panel/95 hover:border-lava/30 pointer-events-auto flex
                        items-start gap-2.5 rounded-lg border px-3 py-2.5 shadow-2xl
                        backdrop-blur-md transition-colors"
                    @click="store.dismiss(t.id)"
                >
                    <Icon
                        :name="ICONS[t.kind]"
                        size="15"
                        class="mt-0.5 shrink-0"
                        :class="TONES[t.kind]"
                    />
                    <div class="min-w-0 flex-1">
                        <div class="truncate text-xs font-semibold text-white">{{ t.title }}</div>
                        <div class="text-dim line-clamp-2 text-[11px]">{{ t.text }}</div>
                    </div>
                    <button
                        class="text-dim shrink-0 hover:text-white"
                        title="Dismiss"
                        @click.prevent.stop="store.dismiss(t.id)"
                    >
                        <Icon name="heroicons:x-mark" size="12" />
                    </button>
                </NuxtLink>
            </TransitionGroup>
        </div>
    </Teleport>
</template>
