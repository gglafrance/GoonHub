<script setup lang="ts">
import type { Actor } from '~/types/actor';

const { containerClass } = useContentWidth();

// Count shown on the Markers tab (null until known)
const { fetchAllMarkers } = useApiMarkers();
const markersTotal = ref<number | null>(null);
const loadMarkersTotal = async ({ id }: Actor) => {
    try {
        const res = await fetchAllMarkers(1, 1, 'recent', {
            actor_id: String(id),
            live_only: 'true',
        });
        markersTotal.value = res.pagination.total_items;
    } catch {
        markersTotal.value = null;
    }
};

const {
    entity: actor,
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
} = useEntityPage<Actor>('actor', loadMarkersTotal);

// Tabs: the actor's scenes (default) and the markers of these scenes (?tab=markers)
type ActorTab = 'scenes' | 'markers';
const actorTabs: { id: ActorTab; label: string; icon: string }[] = [
    { id: 'scenes', label: 'Scenes', icon: 'heroicons:film' },
    { id: 'markers', label: 'Markers', icon: 'heroicons:bookmark' },
];
const activeTab = useUrlQueryRef<ActorTab>('tab', 'scenes', (raw) =>
    raw === 'scenes' || raw === 'markers' ? raw : undefined,
);
// The scene selection and its toolbar belong to the scenes tab
watch(activeTab, (tab) => {
    if (tab !== 'scenes') sceneList.selectMode.value = false;
});
const tabCount = (tab: ActorTab) => (tab === 'scenes' ? sceneList.total.value : markersTotal.value);

// Details collapsed state (collapsed by default on mobile)
const detailsExpanded = ref(false);

const pageTitle = computed(() => actor.value?.name || 'Actor');
useHead({ title: pageTitle });

// Dynamic OG metadata
watch(
    actor,
    (a) => {
        if (a) {
            useSeoMeta({
                title: a.name,
                ogTitle: a.name,
                description: `${a.name} - ${a.scene_count} scenes on GoonHub`,
                ogDescription: `${a.name} - ${a.scene_count} scenes on GoonHub`,
                ogImage: a.image_url || undefined,
                ogType: 'profile',
            });
        }
    },
    { immediate: true },
);

const formatAge = (birthday: string) => {
    const birthDate = new Date(birthday);
    const today = new Date();
    let age = today.getFullYear() - birthDate.getFullYear();
    const monthDiff = today.getMonth() - birthDate.getMonth();
    if (monthDiff < 0 || (monthDiff === 0 && today.getDate() < birthDate.getDate())) {
        age--;
    }
    return age;
};

const formatHeight = (cm: number) => {
    const feet = Math.floor(cm / 30.48);
    const inches = Math.round((cm % 30.48) / 2.54);
    return `${feet}'${inches}" (${cm}cm)`;
};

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
                Back to Actors
            </button>

            <!-- Loading State -->
            <div v-if="isLoading" class="flex h-64 items-center justify-center">
                <LoadingSpinner label="Loading actor..." />
            </div>

            <!-- Error State -->
            <ErrorAlert v-else-if="error" :message="error" />

            <!-- Actor Details -->
            <div v-else-if="actor" class="space-y-6">
                <!-- Header Section -->
                <div class="flex flex-col gap-6 sm:flex-row">
                    <!-- Actor Image + Rating -->
                    <div class="flex shrink-0 flex-col items-center gap-3">
                        <div
                            class="bg-surface border-border h-64 w-48 overflow-hidden rounded-lg
                                border"
                        >
                            <img
                                v-if="actor.image_url"
                                :src="actor.image_url"
                                :alt="actor.name"
                                class="h-full w-full object-cover"
                            />
                            <div
                                v-else
                                class="text-dim flex h-full w-full items-center justify-center"
                            >
                                <Icon name="heroicons:user" size="64" />
                            </div>
                        </div>

                        <EntityRatingLike :interactions="interactions" />
                    </div>

                    <!-- Basic Info -->
                    <div class="flex-1">
                        <div class="flex items-start justify-between gap-3">
                            <div class="min-w-0 flex-1">
                                <h1 class="truncate text-xl font-bold text-white sm:text-2xl">
                                    {{ actor.name }}
                                </h1>
                                <AliasesPanel
                                    kind="actor"
                                    :entity-id="actor.id"
                                    :aliases="actor.aliases || []"
                                    :editable="canManage"
                                    @updated="onAliasesUpdated"
                                />
                                <div class="text-dim mt-1 text-sm">
                                    {{ actor.scene_count }}
                                    {{ actor.scene_count === 1 ? 'scene' : 'scenes' }}
                                </div>
                                <DuelsRankBadge :id="actor.id" type="actor" class="mt-2" />
                                <TorrentsRssFollowButton
                                    class="mt-2 inline-block"
                                    :actor-id="actor.id"
                                    :actor-name="actor.name"
                                />
                                <PmvMakeButton
                                    v-if="(actor.scene_count ?? 0) > 0"
                                    :source="{
                                        kind: 'actor',
                                        actor_id: actor.id,
                                        name: actor.name,
                                    }"
                                    button-class="border-border bg-panel text-dim hover:text-lava
                                        hover:border-lava/50 mt-2 inline-flex items-center gap-1
                                        rounded-lg border px-2.5 py-1 text-xs transition-colors"
                                />
                            </div>

                            <EntityAdminActions kind="actor" :can="can" @open="dialog = $event" />
                        </div>

                        <!-- Quick Info - Desktop only -->
                        <div class="mt-4 hidden grid-cols-2 gap-3 text-sm sm:grid">
                            <div v-if="actor.nationality">
                                <span class="text-dim">Nationality:</span>
                                <span class="ml-1 text-white">{{ actor.nationality }}</span>
                            </div>
                            <div v-if="actor.birthday">
                                <span class="text-dim">Age:</span>
                                <span class="ml-1 text-white">{{ formatAge(actor.birthday) }}</span>
                            </div>
                            <div v-if="actor.height_cm">
                                <span class="text-dim">Height:</span>
                                <span class="ml-1 text-white">{{
                                    formatHeight(actor.height_cm)
                                }}</span>
                            </div>
                            <div v-if="actor.measurements">
                                <span class="text-dim">Measurements:</span>
                                <span class="ml-1 text-white">{{ actor.measurements }}</span>
                            </div>
                            <div v-if="actor.hair_color">
                                <span class="text-dim">Hair:</span>
                                <span class="ml-1 text-white">{{ actor.hair_color }}</span>
                            </div>
                            <div v-if="actor.eye_color">
                                <span class="text-dim">Eyes:</span>
                                <span class="ml-1 text-white">{{ actor.eye_color }}</span>
                            </div>
                        </div>
                    </div>
                </div>

                <!-- Mobile: Collapsible Details Section -->
                <EntityMobileDetails v-model:expanded="detailsExpanded" label="Actor Details">
                    <!-- Quick Info (mobile) -->
                    <div class="border-border bg-surface rounded-lg border p-4">
                        <h3 class="mb-3 text-xs font-semibold text-white uppercase">Quick Info</h3>
                        <dl class="grid grid-cols-2 gap-2 text-sm">
                            <div v-if="actor.nationality">
                                <dt class="text-dim text-[11px]">Nationality</dt>
                                <dd class="text-white">{{ actor.nationality }}</dd>
                            </div>
                            <div v-if="actor.birthday">
                                <dt class="text-dim text-[11px]">Age</dt>
                                <dd class="text-white">{{ formatAge(actor.birthday) }}</dd>
                            </div>
                            <div v-if="actor.height_cm">
                                <dt class="text-dim text-[11px]">Height</dt>
                                <dd class="text-white">
                                    {{ formatHeight(actor.height_cm) }}
                                </dd>
                            </div>
                            <div v-if="actor.measurements">
                                <dt class="text-dim text-[11px]">Measurements</dt>
                                <dd class="text-white">{{ actor.measurements }}</dd>
                            </div>
                            <div v-if="actor.hair_color">
                                <dt class="text-dim text-[11px]">Hair</dt>
                                <dd class="text-white">{{ actor.hair_color }}</dd>
                            </div>
                            <div v-if="actor.eye_color">
                                <dt class="text-dim text-[11px]">Eyes</dt>
                                <dd class="text-white">{{ actor.eye_color }}</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Demographics (mobile) -->
                    <div
                        v-if="
                            actor.birthplace || actor.ethnicity || actor.astrology || actor.birthday
                        "
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-xs font-semibold text-white uppercase">
                            Demographics
                        </h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.birthday" class="flex justify-between">
                                <dt class="text-dim">Birthday</dt>
                                <dd class="text-white">
                                    <UiFormattedDate :datetime="actor.birthday" utc />
                                </dd>
                            </div>
                            <div v-if="actor.birthplace" class="flex justify-between">
                                <dt class="text-dim">Birthplace</dt>
                                <dd class="text-white">{{ actor.birthplace }}</dd>
                            </div>
                            <div v-if="actor.ethnicity" class="flex justify-between">
                                <dt class="text-dim">Ethnicity</dt>
                                <dd class="text-white">{{ actor.ethnicity }}</dd>
                            </div>
                            <div v-if="actor.astrology" class="flex justify-between">
                                <dt class="text-dim">Astrology</dt>
                                <dd class="text-white">{{ actor.astrology }}</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Career Info (mobile) -->
                    <div
                        v-if="actor.career_start_year || actor.career_end_year"
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-xs font-semibold text-white uppercase">Career</h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.career_start_year" class="flex justify-between">
                                <dt class="text-dim">Career Start</dt>
                                <dd class="text-white">{{ actor.career_start_year }}</dd>
                            </div>
                            <div v-if="actor.career_end_year" class="flex justify-between">
                                <dt class="text-dim">Career End</dt>
                                <dd class="text-white">{{ actor.career_end_year }}</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Physical Attributes (mobile) -->
                    <div
                        v-if="
                            actor.weight_kg ||
                            actor.cupsize ||
                            actor.fake_boobs ||
                            actor.same_sex_only
                        "
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-xs font-semibold text-white uppercase">Physical</h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.weight_kg" class="flex justify-between">
                                <dt class="text-dim">Weight</dt>
                                <dd class="text-white">{{ actor.weight_kg }} kg</dd>
                            </div>
                            <div v-if="actor.cupsize" class="flex justify-between">
                                <dt class="text-dim">Cup Size</dt>
                                <dd class="text-white">{{ actor.cupsize }}</dd>
                            </div>
                            <div v-if="actor.fake_boobs" class="flex justify-between">
                                <dt class="text-dim">Enhanced</dt>
                                <dd class="text-white">Yes</dd>
                            </div>
                            <div v-if="actor.same_sex_only" class="flex justify-between">
                                <dt class="text-dim">Same-sex Only</dt>
                                <dd class="text-white">Yes</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Body Modifications (mobile) -->
                    <div
                        v-if="actor.tattoos || actor.piercings"
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-xs font-semibold text-white uppercase">
                            Modifications
                        </h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.tattoos">
                                <dt class="text-dim mb-1">Tattoos</dt>
                                <dd class="text-white">{{ actor.tattoos }}</dd>
                            </div>
                            <div v-if="actor.piercings">
                                <dt class="text-dim mb-1">Piercings</dt>
                                <dd class="text-white">{{ actor.piercings }}</dd>
                            </div>
                        </dl>
                    </div>
                </EntityMobileDetails>

                <!-- Desktop: Detailed Info Sections (unchanged) -->
                <div class="hidden gap-6 sm:grid md:grid-cols-2">
                    <!-- Demographics -->
                    <div
                        v-if="
                            actor.birthplace || actor.ethnicity || actor.astrology || actor.birthday
                        "
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-sm font-semibold text-white uppercase">
                            Demographics
                        </h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.birthday" class="flex justify-between">
                                <dt class="text-dim">Birthday</dt>
                                <dd class="text-white">
                                    <UiFormattedDate :datetime="actor.birthday" utc />
                                </dd>
                            </div>
                            <div v-if="actor.birthplace" class="flex justify-between">
                                <dt class="text-dim">Birthplace</dt>
                                <dd class="text-white">{{ actor.birthplace }}</dd>
                            </div>
                            <div v-if="actor.ethnicity" class="flex justify-between">
                                <dt class="text-dim">Ethnicity</dt>
                                <dd class="text-white">{{ actor.ethnicity }}</dd>
                            </div>
                            <div v-if="actor.astrology" class="flex justify-between">
                                <dt class="text-dim">Astrology</dt>
                                <dd class="text-white">{{ actor.astrology }}</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Career Info -->
                    <div
                        v-if="actor.career_start_year || actor.career_end_year"
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-sm font-semibold text-white uppercase">Career</h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.career_start_year" class="flex justify-between">
                                <dt class="text-dim">Career Start</dt>
                                <dd class="text-white">{{ actor.career_start_year }}</dd>
                            </div>
                            <div v-if="actor.career_end_year" class="flex justify-between">
                                <dt class="text-dim">Career End</dt>
                                <dd class="text-white">{{ actor.career_end_year }}</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Physical Attributes -->
                    <div
                        v-if="
                            actor.weight_kg ||
                            actor.cupsize ||
                            actor.fake_boobs ||
                            actor.same_sex_only
                        "
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-sm font-semibold text-white uppercase">
                            Physical Attributes
                        </h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.weight_kg" class="flex justify-between">
                                <dt class="text-dim">Weight</dt>
                                <dd class="text-white">{{ actor.weight_kg }} kg</dd>
                            </div>
                            <div v-if="actor.cupsize" class="flex justify-between">
                                <dt class="text-dim">Cup Size</dt>
                                <dd class="text-white">{{ actor.cupsize }}</dd>
                            </div>
                            <div v-if="actor.fake_boobs" class="flex justify-between">
                                <dt class="text-dim">Enhanced</dt>
                                <dd class="text-white">Yes</dd>
                            </div>
                            <div v-if="actor.same_sex_only" class="flex justify-between">
                                <dt class="text-dim">Same-sex Only</dt>
                                <dd class="text-white">Yes</dd>
                            </div>
                        </dl>
                    </div>

                    <!-- Body Modifications -->
                    <div
                        v-if="actor.tattoos || actor.piercings"
                        class="border-border bg-surface rounded-lg border p-4"
                    >
                        <h3 class="mb-3 text-sm font-semibold text-white uppercase">
                            Body Modifications
                        </h3>
                        <dl class="space-y-2 text-sm">
                            <div v-if="actor.tattoos">
                                <dt class="text-dim mb-1">Tattoos</dt>
                                <dd class="text-white">{{ actor.tattoos }}</dd>
                            </div>
                            <div v-if="actor.piercings">
                                <dt class="text-dim mb-1">Piercings</dt>
                                <dd class="text-white">{{ actor.piercings }}</dd>
                            </div>
                        </dl>
                    </div>
                </div>

                <!-- Tabs: scenes and the markers of these scenes -->
                <div>
                    <!-- The border is on the outer box and the scroller overlaps it by 1px, so the
                         active tab underline covers the border -->
                    <div class="border-border mb-4 border-b" role="tablist">
                        <div
                            class="scrollbar-none -mb-px flex gap-1 overflow-x-auto
                                overflow-y-hidden"
                        >
                            <button
                                v-for="tab in actorTabs"
                                :key="tab.id"
                                type="button"
                                role="tab"
                                :aria-selected="activeTab === tab.id"
                                class="flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-2
                                    text-xs font-medium transition-colors"
                                :class="
                                    activeTab === tab.id
                                        ? 'border-lava text-white'
                                        : 'text-dim border-transparent hover:text-white'
                                "
                                @click="activeTab = tab.id"
                            >
                                <Icon
                                    :name="tab.icon"
                                    size="14"
                                    :class="activeTab === tab.id ? 'text-lava' : ''"
                                />
                                {{ tab.label }}
                                <span
                                    v-if="tabCount(tab.id) !== null"
                                    class="rounded-full px-1.5 font-mono text-[10px] leading-4"
                                    :class="
                                        activeTab === tab.id
                                            ? 'bg-lava/15 text-lava'
                                            : 'text-dim bg-white/5'
                                    "
                                >
                                    {{ tabCount(tab.id) }}
                                </span>
                            </button>
                        </div>
                    </div>

                    <ActorsMarkersTab v-if="activeTab === 'markers'" :actor-id="actor.id" />

                    <EntityScenesPanel v-else :list="sceneList" />
                </div>
            </div>

            <!-- Dialogs -->
            <ActorsEditModal
                v-if="actor && dialog === 'edit'"
                :actor="actor"
                visible
                @close="closeDialog"
                @updated="onUpdated"
            />
            <ActorsEditModal
                v-else-if="dialog === 'create'"
                :actor="null"
                visible
                @close="closeDialog"
                @created="goToEntity($event.uuid)"
            />
            <PorndbFetchMetadataModal
                v-else-if="actor && dialog === 'fetch'"
                visible
                kind="actor"
                :name="actor.name"
                :current="actor"
                @close="closeDialog"
                @apply="applyMetadata"
            />
            <MergeEntityModal
                v-else-if="actor && dialog === 'merge'"
                visible
                kind="actor"
                :source="actor"
                @close="closeDialog"
                @merged="goToEntity"
            />
            <EntityDeleteModal
                v-else-if="actor && dialog === 'delete'"
                visible
                kind="actor"
                :entity="actor"
                @close="closeDialog"
                @deleted="onDeleted"
            />
        </div>
    </div>
</template>
