<script setup lang="ts">
import type { EntityKind } from '~/types/entity';

/**
 * Page of the list of actors or studios. Slots: `filters` (before the sort), the grid of the
 * loaded items, and `dialog` (creation), shown while creating.
 */
const props = defineProps<{
    kind: EntityKind;
    icon: string;
    list: ReturnType<typeof useEntityIndex>;
}>();

const {
    items,
    total,
    currentPage,
    limit,
    showSelector,
    maxLimit,
    setPageSize,
    searchQuery,
    sortOrder,
    isLoading,
    error,
} = props.list;

const label = computed(() => (props.kind === 'actor' ? 'Actor' : 'Studio'));

const sortOptions = [
    { value: 'name_asc', label: 'Name A-Z' },
    { value: 'name_desc', label: 'Name Z-A' },
    { value: 'scene_count_desc', label: 'Most Scenes' },
    { value: 'scene_count_asc', label: 'Least Scenes' },
    { value: 'created_at_desc', label: 'Newest' },
    { value: 'created_at_asc', label: 'Oldest' },
];

const perms = useMyPermissions();
const canManage = computed(() => perms.has(`${props.kind}s:manage`));

const router = useRouter();
const showCreate = ref(false);
const closeCreate = () => {
    showCreate.value = false;
};
const onCreated = (created: { uuid: string }) => {
    closeCreate();
    router.push(`/${props.kind}s/${created.uuid}`);
};
</script>

<template>
    <div class="min-h-screen px-4 py-6 sm:px-5">
        <div class="mx-auto max-w-415">
            <!-- Header -->
            <div class="mb-6">
                <div class="flex items-center justify-between">
                    <h1 class="text-lg font-semibold text-white">{{ label }}s</h1>
                    <div class="flex items-center gap-2">
                        <button
                            v-if="canManage"
                            class="bg-lava hover:bg-lava-glow flex items-center gap-1 rounded-lg
                                px-3 py-1.5 text-xs font-semibold text-white transition-colors"
                            @click="showCreate = true"
                        >
                            <Icon name="heroicons:plus" size="14" />
                            New {{ label }}
                        </button>
                        <span
                            class="border-border bg-panel text-dim rounded-full border px-2.5 py-0.5
                                font-mono text-[11px]"
                        >
                            {{ total }} {{ kind }}s
                        </span>
                    </div>
                </div>

                <!-- Search bar and sort -->
                <div class="mt-4 flex gap-3">
                    <div class="relative flex-1">
                        <Icon
                            name="heroicons:magnifying-glass"
                            size="16"
                            class="text-dim absolute top-1/2 left-3 -translate-y-1/2"
                        />
                        <input
                            v-model="searchQuery"
                            type="text"
                            :placeholder="`Search ${kind}s...`"
                            class="border-border bg-panel focus:border-lava/50 focus:ring-lava/20
                                w-full rounded-lg border py-2 pr-3 pl-9 text-sm text-white
                                placeholder-white/40 transition-all focus:ring-2 focus:outline-none"
                        />
                    </div>

                    <slot name="filters" />
                    <UiSortSelect v-model="sortOrder" :options="sortOptions" />
                </div>
            </div>

            <!-- Error -->
            <ErrorAlert v-if="error" :message="error" class="mb-4" />

            <!-- Loading State -->
            <div
                v-if="isLoading && items.length === 0"
                class="flex h-64 items-center justify-center"
            >
                <LoadingSpinner :label="`Loading ${kind}s...`" />
            </div>

            <!-- Empty State -->
            <div
                v-else-if="items.length === 0"
                class="border-border flex h-64 flex-col items-center justify-center rounded-xl
                    border border-dashed text-center"
            >
                <div
                    class="bg-panel border-border flex h-10 w-10 items-center justify-center
                        rounded-lg border"
                >
                    <Icon :name="icon" size="20" class="text-dim" />
                </div>
                <p class="text-muted mt-3 text-sm">No {{ kind }}s found</p>
                <p v-if="searchQuery" class="text-dim mt-1 text-xs">Try a different search term</p>
            </div>

            <!-- Grid -->
            <div v-else>
                <Pagination
                    v-model="currentPage"
                    position="top"
                    :total="total"
                    :limit="limit"
                    :show-page-size-selector="showSelector"
                    :max-limit="maxLimit"
                    @update:limit="setPageSize"
                />

                <slot />

                <Pagination
                    v-model="currentPage"
                    :total="total"
                    :limit="limit"
                    :show-page-size-selector="showSelector"
                    :max-limit="maxLimit"
                    @update:limit="setPageSize"
                />
            </div>

            <slot v-if="showCreate" name="dialog" :close="closeCreate" :created="onCreated" />
        </div>
    </div>
</template>
