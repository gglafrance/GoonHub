<script setup lang="ts">
// One qBittorrent preference: typed by its current value (toggle, number, text), a select for
// the known enums, read-only with a lock when GoonHub may not change it.
import type { PreferenceDef } from '~/utils/qbittorrentPreferences';

const props = defineProps<{
    def: PreferenceDef;
    value: unknown;
    locked: boolean;
}>();
const emit = defineEmits<{ update: [value: unknown] }>();

const kind = computed(() => preferenceKind(props.value));
const options = computed(() => {
    const opts = props.def.options ?? [];
    // an unknown current value stays selectable (newer qBittorrent, or set elsewhere)
    if (props.value !== undefined && !opts.some((o) => o.value === props.value)) {
        return [...opts, { value: props.value as number | string, label: String(props.value) }];
    }
    return opts;
});

function onSelect(raw: string) {
    const opt = options.value.find((o) => String(o.value) === raw);
    if (opt) emit('update', opt.value);
}

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2 py-1 text-xs text-white outline-none disabled:opacity-50';
</script>

<template>
    <div class="flex items-center justify-between gap-3 text-xs">
        <span class="min-w-0">
            <span class="flex items-center gap-1 text-white">
                {{ def.label }}
                <Icon
                    v-if="locked"
                    name="heroicons:lock-closed"
                    size="11"
                    class="text-dim"
                    title="Cannot be changed from GoonHub"
                />
            </span>
            <span v-if="def.hint" class="text-dim block text-[10px]">{{ def.hint }}</span>
        </span>
        <span class="w-48 shrink-0">
            <select
                v-if="def.options"
                :value="String(value)"
                :disabled="locked"
                :class="input"
                @change="onSelect(($event.target as HTMLSelectElement).value)"
            >
                <option v-for="o in options" :key="String(o.value)" :value="String(o.value)">
                    {{ o.label }}
                </option>
            </select>
            <span v-else-if="kind === 'boolean'" class="flex justify-end">
                <UiToggle
                    :model-value="value === true"
                    :disabled="locked"
                    @update:model-value="emit('update', $event)"
                />
            </span>
            <input
                v-else-if="kind === 'number'"
                type="number"
                :value="value as number"
                :disabled="locked"
                :class="input"
                @change="emit('update', Number(($event.target as HTMLInputElement).value))"
            />
            <input
                v-else
                :value="kind === 'string' ? (value as string) : JSON.stringify(value)"
                :disabled="locked || kind === 'json'"
                :class="input"
                @change="emit('update', ($event.target as HTMLInputElement).value)"
            />
        </span>
    </div>
</template>
