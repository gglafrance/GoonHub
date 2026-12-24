<script setup lang="ts">
import type { Studio } from '~/types/studio';

const { containerClass } = useContentWidth();

const {
    entity: studio,
    isLoading,
    error,
    sceneList,
    interactions,
    canManage,
    can,
    dialog,
    closeDialog,
    goBack,
    onUpdated,
    goToEntity,
    onDeleted,
    onAliasesUpdated,
    applyMetadata,
} = useEntityPage<Studio>('studio');
const { total: scenesTotal } = sceneList;

// Details collapsed state (collapsed by default on mobile)
const detailsExpanded = ref(false);

const pageTitle = computed(() => studio.value?.name || 'Studio');
useHead({ title: pageTitle });

// Dynamic OG metadata
watch(
    studio,
    (s) => {
        if (s) {
            useSeoMeta({
                title: s.name,
                ogTitle: s.name,
                description: s.description || `${s.name} - ${s.scene_count} scenes on GoonHub`,
                ogDescription: s.description || `${s.name} - ${s.scene_count} scenes on GoonHub`,
                ogImage: s.logo || undefined,
                ogType: 'website',
            });
        }
    },
    { immediate: true },
);

definePageMeta({
    middleware: ['auth'],
});
</script>

<template>
    <div class="min-h-screen px-4 py-6 sm:px-5">
        <div :class="containerClass">
            <!-- Back Button -->
            <button
                class="text-dim hover:text-lava mb-4 flex items-center gap-1 text-sm
                    transition-colors"
                @click="goBack"
            >
                <Icon name="heroicons:arrow-left" size="16" />
                Back to Studios
            </button>

            <!-- Loading State -->
            <div v-if="isLoading" class="flex h-64 items-center justify-center">
                <LoadingSpinner label="Loading studio..." />
            </div>

            <!-- Error State -->
            <ErrorAlert v-else-if="error" :message="error" />

            <!-- Studio Details -->
            <div v-else-if="studio" class="space-y-6">
                <!-- Header Section -->
                <div class="flex flex-col gap-6 sm:flex-row">
                    <!-- Studio Logo + Rating -->
                    <div class="flex shrink-0 flex-col items-center gap-3">
                        <div
                            class="bg-surface border-border h-48 w-48 overflow-hidden rounded-lg
                                border"
                        >
                            <img
                                v-if="studio.logo"
                                :src="studio.logo"
                                :alt="studio.name"
                                class="h-full w-full object-contain p-4"
                            />
                            <div
                                v-else
                                class="text-dim flex h-full w-full items-center justify-center"
                            >
                                <Icon name="heroicons:building-office-2" size="64" />
                            </div>
                        </div>

                        <EntityRatingLike :interactions="interactions" />
                    </div>

                    <!-- Basic Info -->
                    <div class="flex-1">
                        <div class="flex items-start justify-between gap-3">
                            <div class="min-w-0 flex-1">
                                <h1 class="truncate text-xl font-bold text-white sm:text-2xl">
                                    {{ studio.name }}
                                </h1>
                                <AliasesPanel
                                    kind="studio"
                                    :entity-id="studio.id"
                                    :aliases="studio.aliases || []"
                                    :editable="canManage"
                                    @updated="onAliasesUpdated"
                                />
                                <div v-if="studio.short_name" class="text-dim mt-1 text-sm">
                                    {{ studio.short_name }}
                                </div>
                                <div class="text-dim mt-1 text-sm">
                                    {{ studio.scene_count }}
                                    {{ studio.scene_count === 1 ? 'scene' : 'scenes' }}
                                </div>
                                <DuelsRankBadge :id="studio.id" type="studio" class="mt-2" />
                            </div>

                            <EntityAdminActions kind="studio" :can="can" @open="dialog = $event" />
                        </div>

                        <!-- Quick Info - Desktop only -->
                        <div class="mt-4 hidden space-y-2 text-sm sm:block">
                            <div v-if="studio.url">
                                <span class="text-dim">Website:</span>
                                <a
                                    :href="studio.url"
                                    target="_blank"
                                    rel="noopener noreferrer"
                                    class="text-lava hover:text-lava-glow ml-1 transition-colors"
                                >
                                    {{ studio.url }}
                                </a>
                            </div>
                            <div v-if="studio.rating">
                                <span class="text-dim">PornDB Rating:</span>
                                <span class="ml-1 text-white">{{ studio.rating }}</span>
                            </div>
                        </div>

                        <!-- Description - Desktop only -->
                        <div v-if="studio.description" class="mt-4 hidden sm:block">
                            <p class="text-dim text-sm leading-relaxed">
                                {{ studio.description }}
                            </p>
                        </div>
                    </div>
                </div>

                <!-- Mobile: Collapsible Details Section -->
                <EntityMobileDetails
                    v-if="studio.url || studio.rating || studio.description"
                    v-model:expanded="detailsExpanded"
                    label="Studio Details"
                >
                    <div class="border-border bg-surface rounded-lg border p-4">
                        <dl class="space-y-3 text-sm">
                            <div v-if="studio.url">
                                <dt class="text-dim text-[11px] uppercase">Website</dt>
                                <dd>
                                    <a
                                        :href="studio.url"
                                        target="_blank"
                                        rel="noopener noreferrer"
                                        class="text-lava hover:text-lava-glow break-all
                                            transition-colors"
                                    >
                                        {{ studio.url }}
                                    </a>
                                </dd>
                            </div>
                            <div v-if="studio.rating">
                                <dt class="text-dim text-[11px] uppercase">PornDB Rating</dt>
                                <dd class="text-white">{{ studio.rating }}</dd>
                            </div>
                            <div v-if="studio.description">
                                <dt class="text-dim text-[11px] uppercase">Description</dt>
                                <dd class="text-dim mt-1 leading-relaxed">
                                    {{ studio.description }}
                                </dd>
                            </div>
                        </dl>
                    </div>
                </EntityMobileDetails>

                <!-- Scenes Section -->
                <div>
                    <div class="mb-4 flex items-center justify-between">
                        <h2 class="text-sm font-semibold tracking-wide text-white uppercase">
                            Scenes
                        </h2>
                        <div class="flex items-center gap-2">
                            <span
                                class="border-border bg-panel text-dim rounded-full border px-2.5
                                    py-0.5 font-mono text-[11px]"
                            >
                                {{ scenesTotal }} scenes
                            </span>
                        </div>
                    </div>

                    <EntityScenesPanel :list="sceneList" />
                </div>
            </div>

            <!-- Dialogs -->
            <StudiosEditModal
                v-if="studio && dialog === 'edit'"
                :studio="studio"
                visible
                @close="closeDialog"
                @updated="onUpdated"
            />
            <StudiosEditModal
                v-else-if="dialog === 'create'"
                :studio="null"
                visible
                @close="closeDialog"
                @created="goToEntity($event.uuid)"
            />
            <PorndbFetchMetadataModal
                v-else-if="studio && dialog === 'fetch'"
                visible
                kind="studio"
                :name="studio.name"
                :current="studio"
                @close="closeDialog"
                @apply="applyMetadata"
            />
            <MergeEntityModal
                v-else-if="studio && dialog === 'merge'"
                visible
                kind="studio"
                :source="studio"
                @close="closeDialog"
                @merged="goToEntity"
            />
            <EntityDeleteModal
                v-else-if="studio && dialog === 'delete'"
                visible
                kind="studio"
                :entity="studio"
                @close="closeDialog"
                @deleted="onDeleted"
            />
        </div>
    </div>
</template>
