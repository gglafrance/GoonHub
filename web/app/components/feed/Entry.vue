<script setup lang="ts">
import type { FeedGroup } from '~/types/feed';

// One entry of the friends activity feed (docs/ACTIVITY_FEED.md): who, what, when, and the
// subjects (video and marker thumbnails, playlists, people, lobby, list). `compact` is the
// homepage widget look (fewer thumbnails).
const props = withDefaults(defineProps<{ group: FeedGroup; compact?: boolean }>(), {
    compact: false,
});

const actorName = computed(() => props.group.actor.display_name || props.group.actor.username);
const action = computed(() => feedActionText(props.group));
const thumbs = computed(() => props.group.items.filter((it) => feedItemThumb(it) !== null));
const shown = computed(() => thumbs.value.slice(0, props.compact ? 4 : FEED_THUMBS));
const hiddenCount = computed(() => props.group.count - shown.value.length);
const people = computed(() => props.group.items.filter((it) => it.user));
const lobby = computed(() => props.group.items.find((it) => it.lobby)?.lobby ?? null);
const lists = computed(() => props.group.items.filter((it) => it.list));
const playlists = computed(() => props.group.items.filter((it) => it.playlist));
const isSocial = computed(() => props.group.kind === 'friendship' || props.group.kind === 'follow');
</script>

<template>
    <article
        class="border-border bg-panel/60 hover:border-border-hover rounded-xl border p-3
            transition-colors sm:p-4"
    >
        <header class="flex items-start gap-3">
            <NuxtLink :to="profilePath(group.actor.username)" class="shrink-0">
                <SocialUserAvatar
                    :username="group.actor.username"
                    :display-name="group.actor.display_name"
                    :user-id="group.actor.id"
                    :avatar-version="group.actor.avatar_version"
                    :size="compact ? 'sm' : 'md'"
                />
            </NuxtLink>
            <div class="min-w-0 flex-1">
                <p class="text-xs leading-relaxed text-white/80 sm:text-sm">
                    <NuxtLink
                        :to="profilePath(group.actor.username)"
                        class="hover:text-lava font-semibold text-white transition-colors"
                    >
                        {{ actorName }}
                    </NuxtLink>
                    {{ ' ' + action }}
                    <template v-if="isSocial && people.length === 1 && people[0]?.user">
                        <NuxtLink
                            :to="profilePath(people[0].user.username)"
                            class="hover:text-lava font-semibold text-white transition-colors"
                        >
                            {{ people[0].user.display_name || people[0].user.username }}
                        </NuxtLink>
                    </template>
                    <template v-if="playlists.length === 1 && playlists[0]?.playlist">
                        <NuxtLink
                            :to="`/playlists/${playlists[0].playlist.uuid}`"
                            class="hover:text-lava font-semibold text-white transition-colors"
                        >
                            {{ playlists[0].playlist.name }}
                        </NuxtLink>
                    </template>
                    <template v-if="lists.length === 1 && lists[0]?.list">
                        <NuxtLink
                            :to="feedItemLink(lists[0]) ?? ''"
                            class="hover:text-lava font-semibold text-white transition-colors"
                        >
                            {{ lists[0].list.title }}
                        </NuxtLink>
                    </template>
                </p>
                <p class="text-dim mt-0.5 flex items-center gap-1.5 text-[11px]">
                    <Icon :name="feedKindIcon(group.kind)" size="12" />
                    <NuxtTime :datetime="group.created_at" relative />
                </p>
            </div>
        </header>

        <!-- Videos, markers and playlist covers -->
        <div
            v-if="shown.length > 0"
            class="mt-3 grid gap-2"
            :class="compact ? 'grid-cols-4' : 'grid-cols-3 sm:grid-cols-6'"
        >
            <FeedThumb v-for="item in shown" :key="item.activity_id" :item="item" />
            <div
                v-if="hiddenCount > 0 && !compact"
                class="border-border text-dim col-span-full text-[11px]"
            >
                and {{ hiddenCount }} more
            </div>
        </div>

        <!-- New friends and follows (more than one) -->
        <div v-if="isSocial && people.length > 1" class="mt-3 flex flex-wrap gap-2">
            <NuxtLink
                v-for="item in people"
                :key="item.activity_id"
                :to="profilePath(item.user!.username)"
                class="border-border bg-void/60 hover:border-border-hover flex items-center gap-2
                    rounded-full border py-1 pr-3 pl-1 text-xs text-white transition-colors"
            >
                <SocialUserAvatar
                    :username="item.user!.username"
                    :display-name="item.user!.display_name"
                    :user-id="item.user!.id"
                    :avatar-version="item.user!.avatar_version"
                    size="xs"
                />
                {{ item.user!.display_name || item.user!.username }}
            </NuxtLink>
        </div>

        <!-- Several playlists or lists without cover -->
        <div
            v-if="playlists.length > 1 || lists.length > 1"
            class="mt-3 flex flex-wrap gap-2 text-xs"
        >
            <NuxtLink
                v-for="item in [...playlists, ...lists]"
                :key="item.activity_id"
                :to="feedItemLink(item) ?? ''"
                class="border-border bg-void/60 hover:border-lava/40 hover:text-lava rounded-full
                    border px-3 py-1 text-white transition-colors"
            >
                {{ feedItemTitle(item) }}
            </NuxtLink>
        </div>

        <!-- Public lobby still open -->
        <div
            v-if="lobby"
            class="border-border bg-void/60 mt-3 flex items-center justify-between gap-3 rounded-lg
                border px-3 py-2"
        >
            <span class="flex min-w-0 items-center gap-2 text-xs text-white">
                <span class="bg-lava h-2 w-2 shrink-0 animate-pulse rounded-full" />
                <span class="truncate">{{ lobby.name }}</span>
            </span>
            <NuxtLink
                :to="`/together/${lobby.uuid}`"
                class="bg-lava/10 text-lava hover:bg-lava/20 shrink-0 rounded-full px-3 py-1
                    text-[11px] font-semibold transition-colors"
            >
                Join
            </NuxtLink>
        </div>
    </article>
</template>
