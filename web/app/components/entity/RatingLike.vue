<script setup lang="ts">
/** Stars and like button of an actor or a studio page. */
const props = defineProps<{
    interactions: ReturnType<typeof useEntityInteractions>;
}>();

const {
    displayRating,
    isHovering,
    liked,
    likeAnimating,
    starState,
    hoverStar,
    leaveStars,
    clickStar,
    toggleLike,
} = props.interactions;
</script>

<template>
    <div class="flex items-center gap-3">
        <!-- Rating -->
        <div class="flex flex-col items-center gap-1">
            <div class="flex items-center gap-[3px]" @mouseleave="leaveStars">
                <div
                    v-for="star in 5"
                    :key="star"
                    class="relative h-[18px] w-[18px] cursor-pointer"
                >
                    <div
                        class="absolute inset-y-0 left-0 z-10 w-1/2"
                        @mouseenter="hoverStar(star, true)"
                        @click="clickStar(star, true)"
                    />
                    <div
                        class="absolute inset-y-0 right-0 z-10 w-1/2"
                        @mouseenter="hoverStar(star, false)"
                        @click="clickStar(star, false)"
                    />

                    <Icon
                        name="heroicons:star"
                        size="18"
                        class="absolute inset-0 transition-all duration-150"
                        :class="[isHovering ? 'text-white/30' : 'text-white/15']"
                    />

                    <Icon
                        v-if="starState(star) === 'full'"
                        name="heroicons:star-solid"
                        size="18"
                        class="absolute inset-0 transition-all duration-150"
                        :class="[isHovering ? 'text-lava-glow' : 'text-lava']"
                    />

                    <div
                        v-if="starState(star) === 'half'"
                        class="absolute inset-0 overflow-hidden"
                        style="width: 50%"
                    >
                        <Icon
                            name="heroicons:star-solid"
                            size="18"
                            class="transition-all duration-150"
                            :class="[isHovering ? 'text-lava-glow' : 'text-lava']"
                        />
                    </div>
                </div>
            </div>
            <Transition name="fade" mode="out-in">
                <span
                    v-if="displayRating > 0"
                    :key="displayRating"
                    class="text-[11px] font-medium tabular-nums"
                    :class="[isHovering ? 'text-white/50' : 'text-lava/70']"
                >
                    {{ displayRating.toFixed(1) }}
                </span>
                <span v-else class="text-[10px] text-white/25">Rate</span>
            </Transition>
        </div>

        <!-- Like button -->
        <button
            class="group flex flex-col items-center gap-1 rounded-lg border px-3 py-1.5
                transition-all duration-200"
            :class="[
                liked
                    ? 'border-lava/20 bg-lava/[0.03]'
                    : `border-border hover:border-border-hover bg-white/[0.02]
                        hover:bg-white/[0.04]`,
            ]"
            @click="toggleLike"
        >
            <div
                class="transition-all duration-200"
                :class="[
                    liked ? 'text-lava' : 'text-white/20 group-hover:text-white/40',
                    likeAnimating ? 'scale-125' : 'scale-100',
                ]"
            >
                <Icon :name="liked ? 'heroicons:heart-solid' : 'heroicons:heart'" size="16" />
            </div>
            <span
                class="text-[10px] font-medium transition-colors duration-200"
                :class="[liked ? 'text-lava/60' : 'text-white/25 group-hover:text-white/40']"
            >
                {{ liked ? 'Liked' : 'Like' }}
            </span>
        </button>
    </div>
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
