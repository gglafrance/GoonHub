<script setup lang="ts">
// Empty feed: explains where activities come from (people one follows and friends, their
// privacy) and leads to Find people.
const props = defineProps<{ hasPeople: boolean; filtered: boolean }>();

const perms = useMyPermissions();
const canFollow = computed(() => perms.has('social:use'));

const message = computed(() => {
    if (props.filtered) return 'Nothing matches these filters yet.';
    if (!props.hasPeople) {
        return 'Your feed shows what the people you follow and your friends do: the videos they like and rate, their markers, the playlists and lists they share, their new friends and public lobbies.';
    }
    return 'Nothing new from the people you follow. Each person chooses who sees their activity (Settings > Privacy), so some activities are only shown to their friends.';
});
</script>

<template>
    <div
        class="border-border bg-panel/40 flex flex-col items-center rounded-xl border border-dashed
            px-6 py-12 text-center"
    >
        <div
            class="bg-lava/10 text-lava mb-3 flex h-12 w-12 items-center justify-center
                rounded-full"
        >
            <Icon :name="FEED_ICON" size="22" />
        </div>
        <p class="max-w-md text-sm text-white/80">{{ message }}</p>
        <NuxtLink
            v-if="canFollow && !filtered"
            to="/friends?tab=find"
            class="bg-lava hover:bg-lava/90 mt-4 rounded-full px-4 py-1.5 text-xs font-semibold
                text-white transition-colors"
        >
            Find people to follow
        </NuxtLink>
    </div>
</template>
