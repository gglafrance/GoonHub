<script setup lang="ts">
// The dry run of an adoption: refusals (blocking), warnings, the files adopted (with the entries
// renamed inside qBittorrent) and the files skipped.
import type { TorrentAdoptionPlan } from '~/types/torrentLink';

defineProps<{ plan: TorrentAdoptionPlan; renamed: number }>();
</script>

<template>
    <div class="space-y-2.5 text-xs">
        <div
            v-if="plan.refusals.length"
            class="border-lava/30 bg-lava/5 text-lava rounded-lg border px-3 py-2"
        >
            <p class="mb-1 font-medium">This torrent cannot be adopted:</p>
            <ul class="list-disc space-y-0.5 pl-4">
                <li v-for="(r, i) in plan.refusals" :key="i">{{ r }}</li>
            </ul>
        </div>
        <div
            v-if="plan.warnings.length"
            class="rounded-lg border border-amber-500/30 bg-amber-500/5 px-3 py-2 text-amber-400"
        >
            <ul class="list-disc space-y-0.5 pl-4">
                <li v-for="(w, i) in plan.warnings" :key="i">{{ w }}</li>
            </ul>
        </div>
        <p v-if="plan.save_path" class="text-dim break-all">
            Torrent location: <span class="font-mono text-white">{{ plan.save_path }}</span>
        </p>
        <template v-if="plan.files.length">
            <p class="text-white">
                {{ plan.files.length }} file{{ plan.files.length === 1 ? '' : 's' }} to adopt<span
                    v-if="renamed"
                    class="text-dim"
                >
                    ({{ renamed }} entr{{ renamed === 1 ? 'y' : 'ies' }} renamed inside qBittorrent
                    to point at the library file)</span
                >
            </p>
            <ul
                class="border-border divide-border max-h-64 divide-y overflow-auto rounded-lg
                    border"
            >
                <li v-for="f in plan.files" :key="f.index" class="px-2.5 py-1.5">
                    <p class="truncate text-white" :title="f.path">{{ f.path }}</p>
                    <div class="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-1 text-[10px]">
                        <TorrentsLinkBadge :method="f.method" :level="f.level" />
                        <NuxtLink
                            :to="`/watch/${f.scene_id}`"
                            target="_blank"
                            class="text-lava truncate hover:underline"
                        >
                            {{ f.scene_title || `Scene #${f.scene_id}` }}
                        </NuxtLink>
                        <span
                            v-if="f.rename"
                            class="rounded border border-amber-500/30 px-1 text-amber-400"
                            title="The entry is renamed inside qBittorrent; the library file is untouched"
                        >
                            Entry renamed
                        </span>
                    </div>
                    <p v-if="f.target" class="text-dim mt-0.5 font-mono text-[10px] break-all">
                        <Icon name="heroicons:arrow-right" size="10" />
                        {{ f.target }}
                    </p>
                </li>
            </ul>
        </template>
        <p v-else-if="!plan.refusals.length" class="text-dim">
            No missing file of this torrent was found in the library.
        </p>
        <details v-if="plan.skipped.length" class="text-dim">
            <summary class="cursor-pointer hover:text-white">
                {{ plan.skipped.length }} file{{ plan.skipped.length === 1 ? '' : 's' }} skipped
            </summary>
            <ul class="mt-1 max-h-40 space-y-0.5 overflow-auto text-[11px]">
                <li v-for="s in plan.skipped" :key="s.index" class="truncate" :title="s.path">
                    {{ s.path }}: {{ s.reason }}
                </li>
            </ul>
        </details>
    </div>
</template>
