<script setup lang="ts">
import type { PlaylistVisibility } from '~/types/playlist';

// Name, description and audience of a tier list.
const name = defineModel<string>('name', { required: true });
const description = defineModel<string>('description', { required: true });
const visibility = defineModel<PlaylistVisibility>('visibility', { required: true });
const props = defineProps<{ savedVisibility?: string }>();

const perms = useMyPermissions();
const audiences = computed(() => selectableTierListVisibilities(perms.has, props.savedVisibility));
const audience = computed(() => audiences.value.find((a) => a.value === visibility.value));
const field = `border-border bg-void/80 focus:border-lava/40 w-full rounded-lg border px-3 py-2
    text-xs text-white outline-none placeholder:text-white/30`;
</script>

<template>
    <div class="space-y-3">
        <input
            v-model="name"
            type="text"
            :maxlength="TIER_LIST_NAME_MAX"
            placeholder="Name"
            aria-label="Name"
            :class="field"
        />
        <textarea
            v-model="description"
            rows="2"
            :maxlength="TIER_LIST_DESCRIPTION_MAX"
            placeholder="Description (optional)"
            aria-label="Description"
            :class="[field, 'resize-none']"
        />
        <div v-if="audiences.length > 1">
            <div class="flex flex-wrap gap-1.5" role="group" aria-label="Who sees it">
                <button
                    v-for="a in audiences"
                    :key="a.value"
                    type="button"
                    class="flex items-center gap-1.5 rounded-lg border px-2.5 py-1.5 text-xs
                        transition-colors"
                    :class="
                        a.value === visibility
                            ? 'border-lava/50 bg-lava/10 text-lava'
                            : 'border-border text-dim hover:text-white'
                    "
                    :aria-pressed="a.value === visibility"
                    @click="visibility = a.value"
                >
                    <Icon :name="a.icon" size="13" />
                    {{ a.label }}
                </button>
            </div>
            <p v-if="audience" class="text-dim mt-1.5 text-[11px]">{{ audience.description }}.</p>
        </div>
    </div>
</template>
