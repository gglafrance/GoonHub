<script setup lang="ts">
import type { DuelSession } from '~/types/duels';

// A past session: go on with it, or see the result of a tournament.
const props = defineProps<{ session: DuelSession }>();
const emit = defineEmits<{ remove: [] }>();

const info = computed(() => rankedTypeInfo(props.session.item_type));
const champion = computed(() =>
    props.session.finished_at && props.session.bracket
        ? bracketChampion(props.session.bracket)
        : null,
);
</script>

<template>
    <div class="group flex items-center gap-3 px-1 py-2.5">
        <Icon :name="info.icon" size="16" class="text-lava shrink-0" />
        <NuxtLink :to="`/duels/${session.uuid}`" class="min-w-0 flex-1">
            <div class="truncate text-xs font-medium text-white group-hover:underline">
                {{ session.label }}
            </div>
            <div class="text-dim truncate text-[11px]">
                <template v-if="session.mode === 'bracket'">
                    Tournament of {{ session.bracket?.entrants.length ?? session.items }}
                    <template v-if="champion"> &middot; won by {{ champion.name }}</template>
                </template>
                <template v-else>{{ rankedCount(session.items, session.item_type) }}</template>
                &middot; {{ session.duels }} duel{{ session.duels === 1 ? '' : 's' }} &middot;
                <NuxtTime :datetime="session.updated_at" relative />
            </div>
        </NuxtLink>
        <button
            type="button"
            class="text-dim hover:text-lava shrink-0 p-1"
            title="Remove from this list (your ranking keeps its duels)"
            aria-label="Remove"
            @click="emit('remove')"
        >
            <Icon name="heroicons:x-mark" size="14" />
        </button>
    </div>
</template>
