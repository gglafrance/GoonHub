<script setup lang="ts">
import type { SocialUser } from '~/types/social';

// Filters of the feed page: kinds (chips, none = everything), one person, and my own activity.
defineProps<{ people: SocialUser[] }>();

const filters = defineModel<string[]>('filters', { required: true });
const person = defineModel<number>('person', { required: true });
const includeOwn = defineModel<boolean>('includeOwn', { required: true });

function toggle(id: string) {
    filters.value = filters.value.includes(id)
        ? filters.value.filter((f) => f !== id)
        : [...filters.value, id];
}
</script>

<template>
    <div class="space-y-3">
        <div
            class="scrollbar-none -mx-4 flex gap-1.5 overflow-x-auto px-4 sm:mx-0 sm:flex-wrap
                sm:px-0"
        >
            <button
                type="button"
                class="flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1 text-xs
                    transition-colors"
                :class="
                    filters.length === 0
                        ? 'border-lava/50 bg-lava/10 text-lava'
                        : 'border-border text-dim hover:text-white'
                "
                @click="filters = []"
            >
                All
            </button>
            <button
                v-for="f in FEED_FILTERS"
                :key="f.id"
                type="button"
                class="flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1 text-xs
                    transition-colors"
                :class="
                    filters.includes(f.id)
                        ? 'border-lava/50 bg-lava/10 text-lava'
                        : 'border-border text-dim hover:text-white'
                "
                :aria-pressed="filters.includes(f.id)"
                @click="toggle(f.id)"
            >
                <Icon :name="f.icon" size="12" />
                {{ f.label }}
            </button>
        </div>
        <div class="flex flex-wrap items-center gap-3">
            <div class="w-full sm:w-56">
                <UiSelectMenu
                    :model-value="person"
                    :options="[
                        { value: 0, label: 'Everyone' },
                        ...people.map((p) => ({
                            value: p.id,
                            label: p.display_name || p.username,
                        })),
                    ]"
                    @update:model-value="person = Number($event)"
                />
            </div>
            <label class="text-dim flex cursor-pointer items-center gap-2 text-xs">
                <UiToggle v-model="includeOwn" />
                Include my own activity
            </label>
        </div>
    </div>
</template>
