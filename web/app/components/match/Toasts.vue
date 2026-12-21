<script setup lang="ts">
// Toasts of Swipe Match (stores/swipe.ts): an invitation, or a match in a session that is not
// on screen. Shown above the mobile tab bar like the other toasts.
const store = useSwipeStore();
</script>

<template>
    <Teleport to="body">
        <div
            class="pointer-events-none fixed right-4 bottom-[calc(1rem+var(--app-bottom-clear))]
                z-[60] flex w-80 max-w-[calc(100vw-2rem)] flex-col gap-2"
        >
            <TransitionGroup
                enter-from-class="translate-y-2 opacity-0"
                leave-to-class="opacity-0"
                enter-active-class="transition duration-200"
                leave-active-class="transition duration-200"
            >
                <div
                    v-for="t in store.toasts"
                    :key="t.key"
                    class="border-border bg-panel/95 pointer-events-auto flex items-center gap-2.5
                        rounded-lg border px-3 py-2.5 shadow-2xl backdrop-blur-md"
                    role="status"
                >
                    <img
                        v-if="t.thumbnail"
                        :src="t.thumbnail"
                        alt=""
                        class="aspect-video w-14 shrink-0 rounded bg-black object-cover"
                    />
                    <Icon
                        v-else
                        name="heroicons:heart-solid"
                        size="16"
                        class="text-lava shrink-0"
                    />
                    <NuxtLink
                        :to="swipePath(t.sessionId)"
                        class="min-w-0 flex-1 text-xs"
                        @click="store.dismiss(t.key)"
                    >
                        <span class="text-lava block font-semibold">
                            {{ t.kind === 'match' ? "It's a match!" : 'Swipe Match' }}
                        </span>
                        <span class="block truncate text-white">
                            {{ t.kind === 'match' ? t.text : `${t.text} invites you to swipe` }}
                        </span>
                        <span class="text-dim block truncate text-[11px]">{{ t.session }}</span>
                    </NuxtLink>
                    <button
                        type="button"
                        class="text-dim shrink-0 hover:text-white"
                        aria-label="Dismiss"
                        @click="store.dismiss(t.key)"
                    >
                        <Icon name="heroicons:x-mark" size="12" />
                    </button>
                </div>
            </TransitionGroup>
        </div>
    </Teleport>
</template>
