<script setup lang="ts">
import type { TvEditorChannel } from '~/types/tv';

// A channel in the list of its editors: what it airs, who sees it, whether its schedule follows
// its rules, and the actions.
const props = defineProps<{
    channel: TvEditorChannel;
    first: boolean;
    last: boolean;
    busy: boolean;
    /** No room for a copy */
    full: boolean;
}>();

const emit = defineEmits<{
    toggle: [];
    up: [];
    down: [];
    edit: [];
    duplicate: [];
    regenerate: [];
    delete: [];
}>();

const summary = computed(() => {
    const parts = [describeTvRules(props.channel.rules).join(', ')];
    const slots = props.channel.slots.length;
    if (slots) parts.push(slots === 1 ? '1 time slot' : `${slots} time slots`);
    if (props.channel.audience === 'roles')
        parts.push(`for ${props.channel.roles.join(', ') || 'nobody'}`);
    return parts.join(' / ');
});

const icon =
    'flex h-8 w-8 items-center justify-center rounded-md text-dim transition-colors hover:bg-white/10 hover:text-white disabled:pointer-events-none disabled:opacity-30';
</script>

<template>
    <div class="settings-panel flex flex-wrap items-center gap-x-3 gap-y-2 p-3">
        <span class="text-dim w-8 text-right font-mono text-sm tabular-nums">
            {{ channel.number }}
        </span>
        <TvChannelLogo :channel="channel" :class="{ 'opacity-40': !channel.enabled }" />
        <button type="button" class="min-w-0 flex-1 basis-40 text-left" @click="emit('edit')">
            <span class="block truncate text-sm font-semibold text-white">{{ channel.name }}</span>
            <span class="text-dim block truncate text-[13px]" :title="summary">{{ summary }}</span>
            <span v-if="channel.schedule_error" class="text-lava block text-[13px]">
                {{ channel.schedule_error }}
            </span>
        </button>
        <div class="flex items-center gap-0.5">
            <button
                v-if="channel.outdated && channel.enabled"
                type="button"
                class="settings-button mr-1"
                title="The schedule was made before the last changes"
                :disabled="busy"
                @click="emit('regenerate')"
            >
                Update the schedule
            </button>
            <button
                type="button"
                :class="icon"
                title="Move up"
                aria-label="Move up"
                :disabled="busy || first"
                @click="emit('up')"
            >
                <Icon name="heroicons:chevron-up" size="16" />
            </button>
            <button
                type="button"
                :class="icon"
                title="Move down"
                aria-label="Move down"
                :disabled="busy || last"
                @click="emit('down')"
            >
                <Icon name="heroicons:chevron-down" size="16" />
            </button>
            <button
                type="button"
                :class="icon"
                title="Edit"
                aria-label="Edit"
                @click="emit('edit')"
            >
                <Icon name="heroicons:pencil-square" size="16" />
            </button>
            <button
                type="button"
                :class="icon"
                title="Duplicate"
                aria-label="Duplicate"
                :disabled="busy || full"
                @click="emit('duplicate')"
            >
                <Icon name="heroicons:document-duplicate" size="16" />
            </button>
            <button
                type="button"
                :class="icon"
                title="Delete"
                aria-label="Delete"
                :disabled="busy"
                @click="emit('delete')"
            >
                <Icon name="heroicons:trash" size="16" />
            </button>
            <UiToggle
                class="ml-2"
                :model-value="channel.enabled"
                :disabled="busy"
                :aria-label="`${channel.name} on the TV`"
                @update:model-value="emit('toggle')"
            />
        </div>
    </div>
</template>
