<script setup lang="ts">
import type { PmvVisibility } from '~/types/pmv';

// Who sees the PMV (docs/PMV.md "Sharing"): the audiences the permissions of the user allow.
const props = defineProps<{ modelValue: PmvVisibility }>();
const emit = defineEmits<{ 'update:modelValue': [value: PmvVisibility] }>();

const perms = useMyPermissions();
const options = computed(() => selectablePmvAudiences(props.modelValue, perms.has));
const current = computed(() => pmvAudience(props.modelValue));
</script>

<template>
    <div class="space-y-2">
        <div class="bg-surface flex flex-wrap gap-0.5 rounded-lg p-0.5">
            <button
                v-for="opt in options"
                :key="opt.value"
                type="button"
                class="flex min-w-[4.5rem] flex-1 items-center justify-center gap-1.5 rounded-md
                    py-1.5 text-[11px] font-medium transition-all"
                :class="
                    modelValue === opt.value
                        ? 'bg-lava/15 text-lava shadow-sm'
                        : 'text-dim hover:text-white'
                "
                :title="opt.description"
                :aria-pressed="modelValue === opt.value"
                @click="emit('update:modelValue', opt.value)"
            >
                <Icon :name="opt.icon" size="12" />
                {{ opt.label }}
            </button>
        </div>
        <p class="text-dim text-[11px]">
            {{ current.description }}.
            <template v-if="modelValue !== 'private'">
                They hear the music. A scene they may not see is replaced by another of the PMV.
            </template>
        </p>
    </div>
</template>
