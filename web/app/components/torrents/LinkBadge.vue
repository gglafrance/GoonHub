<script setup lang="ts">
// Small pill telling how a torrent file is linked to a library scene: the method and the piece
// verification level ("Pieces (full)", "Path", "Manual"...). Nothing when not linked.
import type { TorrentLinkLevel } from '~/types/torrentLink';

const props = defineProps<{
    method: string | null | undefined;
    level?: TorrentLinkLevel | null;
}>();

const label = computed(() => linkBadgeLabel(props.method, props.level));
</script>

<template>
    <span
        v-if="label"
        class="inline-flex shrink-0 items-center gap-0.5 rounded-full border px-1.5 py-px
            text-[10px] whitespace-nowrap"
        :class="annotationToneClasses(linkBadgeTone(method, level))"
        :title="linkBadgeTitle(method, level)"
    >
        <Icon
            :name="
                level === 'full' || method === 'pieces_root'
                    ? 'heroicons:check-badge'
                    : 'heroicons:link'
            "
            size="10"
        />
        {{ label }}
    </span>
</template>
