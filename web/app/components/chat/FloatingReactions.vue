<script setup lang="ts">
// Reactions floating over a video (Goon2gether, TV), in a positioned parent. add() floats one,
// with the name of who sent it when it is known. Bounded: the oldest go when too many float at
// once.
const MAX_FLOATING = 30;
const DURATION_MS = 3200;

interface Floating {
    id: number;
    emote: string;
    username?: string;
    left: number;
    drift: number;
    scale: number;
}

const { byName, load } = useTogetherEmotes();
onMounted(() => load());

const floating = ref<Floating[]>([]);
let nextId = 0;
const timers = new Set<ReturnType<typeof setTimeout>>();

const add = (emote: string, username?: string) => {
    const item: Floating = {
        id: ++nextId,
        emote,
        username,
        left: 8 + Math.random() * 84,
        drift: (Math.random() * 2 - 1) * 40,
        scale: 0.85 + Math.random() * 0.4,
    };
    const next = [...floating.value, item];
    floating.value = next.length > MAX_FLOATING ? next.slice(next.length - MAX_FLOATING) : next;
    const timer = setTimeout(() => {
        timers.delete(timer);
        floating.value = floating.value.filter((f) => f.id !== item.id);
    }, DURATION_MS);
    timers.add(timer);
};

onBeforeUnmount(() => {
    for (const t of timers) clearTimeout(t);
    timers.clear();
});

const emoteUrl = (value: string) =>
    isCustomEmoteReaction(value)
        ? (byName.value.get(value.slice(1, -1).toLowerCase())?.url ?? null)
        : null;

defineExpose({ add });
</script>

<template>
    <div class="floating-reactions" aria-hidden="true">
        <div
            v-for="f in floating"
            :key="f.id"
            class="floating-reaction"
            :style="{
                left: `${f.left}%`,
                '--drift': `${f.drift}px`,
                '--scale': f.scale,
                animationDuration: `${DURATION_MS}ms`,
            }"
        >
            <img
                v-if="emoteUrl(f.emote)"
                :src="emoteUrl(f.emote) ?? undefined"
                :alt="f.emote"
                class="h-10 w-10 object-contain"
            />
            <span v-else class="text-3xl leading-none">{{ f.emote }}</span>
            <span v-if="f.username" class="floating-reaction__name">{{ f.username }}</span>
        </div>
    </div>
</template>

<style scoped>
.floating-reactions {
    position: absolute;
    inset: 0;
    pointer-events: none;
    overflow: hidden;
    z-index: 15;
}

.floating-reaction {
    position: absolute;
    bottom: 12%;
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 2px;
    animation-name: floating-rise;
    animation-timing-function: cubic-bezier(0.2, 0.6, 0.4, 1);
    animation-fill-mode: forwards;
    filter: drop-shadow(0 2px 6px rgba(0, 0, 0, 0.6));
}

.floating-reaction__name {
    font-size: 9px;
    color: rgba(255, 255, 255, 0.7);
    max-width: 80px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

@keyframes floating-rise {
    0% {
        transform: translate(-50%, 0) scale(calc(var(--scale) * 0.6));
        opacity: 0;
    }
    12% {
        transform: translate(-50%, -20px) scale(var(--scale));
        opacity: 1;
    }
    80% {
        opacity: 1;
    }
    100% {
        transform: translate(calc(-50% + var(--drift)), -260px) scale(var(--scale));
        opacity: 0;
    }
}

@media (prefers-reduced-motion: reduce) {
    .floating-reaction {
        animation-name: floating-fade;
    }
    @keyframes floating-fade {
        0%,
        80% {
            opacity: 1;
            transform: translate(-50%, 0);
        }
        100% {
            opacity: 0;
            transform: translate(-50%, 0);
        }
    }
}
</style>
