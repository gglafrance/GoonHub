<script setup lang="ts">
import type { PmvProjectItem } from '~/types/pmv';

// A PMV of the hub page (docs/PMV.md).
const props = defineProps<{ project: PmvProjectItem; mine: boolean; busy?: boolean }>();
const emit = defineEmits<{ duplicate: []; delete: []; unpublish: [] }>();

const perms = useMyPermissions();
const audience = computed(() => pmvAudience(props.project.visibility));
const canUnpublish = computed(
    () => !props.mine && props.project.visibility === 'public' && perms.has('pmv:moderate'),
);
const action = 'text-dim hover:text-lava rounded p-1 transition-colors disabled:opacity-50';
</script>

<template>
    <article
        class="group border-border bg-surface hover:border-border-hover overflow-hidden rounded-xl
            border transition-colors"
    >
        <NuxtLink :to="pmvPath(project.uuid)" class="bg-void relative block aspect-video">
            <div
                class="grid h-full w-full gap-px"
                :class="project.covers.length > 1 ? 'grid-cols-2' : 'grid-cols-1'"
            >
                <img
                    v-for="id in project.covers.slice(0, project.covers.length > 3 ? 4 : 2)"
                    :key="id"
                    :src="`/thumbnails/${id}?size=sm`"
                    class="h-full min-h-0 w-full object-cover"
                    alt=""
                    loading="lazy"
                />
            </div>
            <span
                class="absolute inset-0 flex items-center justify-center bg-black/30 opacity-0
                    transition-opacity group-hover:opacity-100"
            >
                <Icon name="heroicons:play-solid" size="36" class="text-white" />
            </span>
            <span
                class="absolute right-2 bottom-2 rounded bg-black/70 px-1.5 py-0.5 font-mono
                    text-[10px] text-white"
            >
                {{ formatPmvTime(project.duration) }}
            </span>
        </NuxtLink>
        <div class="space-y-1 p-3">
            <div class="flex items-center gap-2">
                <NuxtLink
                    :to="mine ? pmvEditPath(project.uuid) : pmvPath(project.uuid)"
                    class="hover:text-lava min-w-0 flex-1 truncate text-sm font-medium text-white"
                >
                    {{ project.name }}
                </NuxtLink>
                <Icon
                    :name="audience.icon"
                    size="13"
                    class="text-dim shrink-0"
                    :title="audience.label"
                />
            </div>
            <p class="text-dim truncate text-[11px]">
                {{ project.track_name }}, {{ project.cut_count }} cuts
                <template v-if="!mine">, by {{ project.owner.username }}</template>
            </p>
            <div class="flex items-center gap-1 pt-1">
                <NuxtLink
                    v-if="mine && project.broken_scenes > 0"
                    :to="pmvEditPath(project.uuid)"
                    class="text-lava text-[11px] hover:underline"
                    title="Some scenes were deleted: their cuts can be replaced in the editor"
                >
                    {{ project.broken_scenes }}
                    {{ project.broken_scenes > 1 ? 'scenes' : 'scene' }} missing
                </NuxtLink>
                <span class="ml-auto flex items-center gap-1">
                    <template v-if="mine">
                        <NuxtLink
                            :to="pmvEditPath(project.uuid)"
                            :class="action"
                            title="Edit"
                            aria-label="Edit"
                        >
                            <Icon name="heroicons:pencil-square" size="15" />
                        </NuxtLink>
                        <button
                            type="button"
                            :class="action"
                            :disabled="busy"
                            title="Duplicate"
                            aria-label="Duplicate"
                            @click="emit('duplicate')"
                        >
                            <Icon name="heroicons:document-duplicate" size="15" />
                        </button>
                        <button
                            type="button"
                            :class="action"
                            :disabled="busy"
                            title="Delete"
                            aria-label="Delete"
                            @click="emit('delete')"
                        >
                            <Icon name="heroicons:trash" size="15" />
                        </button>
                    </template>
                    <button
                        v-else-if="canUnpublish"
                        type="button"
                        class="text-dim hover:text-lava text-[11px]"
                        :disabled="busy"
                        title="Make this PMV private again"
                        @click="emit('unpublish')"
                    >
                        Unpublish
                    </button>
                </span>
            </div>
        </div>
    </article>
</template>
