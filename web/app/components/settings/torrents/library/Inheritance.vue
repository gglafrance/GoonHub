<script setup lang="ts">
// Metadata inheritance: what a scene newly imported from a completed torrent takes from it
// (category and tags as tags, tracker rules, comment as source URL, torrent name).
import type { TorrentInheritanceRules, TorrentNameUse } from '~/types/torrentLink';

defineProps<{ trackers: string[] }>();
const rules = defineModel<TorrentInheritanceRules>({ required: true });

function patch(p: Partial<TorrentInheritanceRules>) {
    rules.value = { ...rules.value, ...p };
}

const nameOptions: { id: TorrentNameUse; label: string }[] = [
    { id: 'off', label: 'Ignore it' },
    { id: 'title', label: 'Use it as the title' },
    { id: 'description', label: 'Put it in the description' },
];

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <div class="glass-panel space-y-4 p-5">
        <div>
            <h3 class="text-sm font-semibold text-white">Metadata inheritance</h3>
            <p class="text-dim mt-0.5 text-[11px]">
                Only applies to scenes newly imported from a completed torrent; existing scenes and
                linked files are never changed.
            </p>
        </div>
        <div class="flex items-center justify-between gap-3">
            <p class="text-xs text-white">qBittorrent category as a tag</p>
            <UiToggle
                :model-value="rules.category_as_tag"
                @update:model-value="patch({ category_as_tag: $event })"
            />
        </div>
        <div class="flex items-center justify-between gap-3">
            <p class="text-xs text-white">qBittorrent tags as tags</p>
            <UiToggle
                :model-value="rules.tags_as_tags"
                @update:model-value="patch({ tags_as_tags: $event })"
            />
        </div>
        <label class="text-dim block text-[11px]">
            Tag prefix (added before the inherited category and tags, may be empty)
            <input
                :value="rules.tag_prefix"
                placeholder="e.g. qbt:"
                :class="input"
                class="sm:max-w-xs"
                @input="patch({ tag_prefix: ($event.target as HTMLInputElement).value })"
            />
        </label>
        <SettingsTorrentsLibraryTrackerRules
            :model-value="rules.tracker_rules"
            :trackers="trackers"
            @update:model-value="patch({ tracker_rules: $event })"
        />
        <div class="flex items-center justify-between gap-3">
            <div>
                <p class="text-xs text-white">Torrent comment as source URL</p>
                <p class="text-dim text-[11px]">When the comment is a link (http or https).</p>
            </div>
            <UiToggle
                :model-value="rules.comment_as_source_url"
                @update:model-value="patch({ comment_as_source_url: $event })"
            />
        </div>
        <fieldset class="text-[11px]">
            <legend class="mb-1 text-xs text-white">Torrent name</legend>
            <div class="flex flex-wrap gap-x-4 gap-y-1">
                <label
                    v-for="o in nameOptions"
                    :key="o.id"
                    class="text-dim flex cursor-pointer items-center gap-1.5 hover:text-white"
                >
                    <input
                        type="radio"
                        name="torrent-name-use"
                        class="accent-lava"
                        :checked="rules.torrent_name === o.id"
                        @change="patch({ torrent_name: o.id })"
                    />
                    {{ o.label }}
                </label>
            </div>
        </fieldset>
    </div>
</template>
