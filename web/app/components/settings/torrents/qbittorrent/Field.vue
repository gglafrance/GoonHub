<script setup lang="ts">
// One qBittorrent preference: typed by its first value (switch, number, text), a list for the
// known enums, read-only when GoonHub may not change it.
import type { PreferenceDef } from '~/utils/qbittorrentPreferences';

const props = defineProps<{
    def: PreferenceDef;
    value: unknown;
    locked: boolean;
    /** Lists and objects can be edited as JSON (raw editor). */
    json?: boolean;
}>();
const emit = defineEmits<{ update: [value: unknown] }>();

// Kept while the field is edited: an emptied number is not another kind of field
const kind = preferenceKind(props.value);
const multiline =
    kind === 'string' &&
    (props.def.key === 'excluded_file_names' || String(props.value).includes('\n'));

const options = computed(() => {
    const opts = props.def.options ?? [];
    // an unknown current value stays selectable (newer qBittorrent, or set elsewhere)
    if (props.value !== undefined && !opts.some((o) => o.value === props.value)) {
        return [...opts, { value: props.value as number | string, label: String(props.value) }];
    }
    return opts;
});
const hint = computed(() =>
    [props.def.hint, props.locked ? 'Cannot be changed from GoonHub.' : '']
        .filter(Boolean)
        .join('. '),
);

const model = <T,>() => computed<T>({ get: () => props.value as T, set: (v) => emit('update', v) });
const flag = model<boolean>();
const number = model<number>();
const text = model<string>();
const choice = model<number | string>();

const badJson = ref(false);
/** Applied when it is valid JSON. */
function onJson(raw: string) {
    try {
        emit('update', JSON.parse(raw));
        badJson.value = false;
    } catch {
        badJson.value = true;
    }
}
</script>

<template>
    <SettingsSelect
        v-if="def.options"
        v-model="choice"
        :label="def.label"
        :hint="hint"
        :options="options"
        :disabled="locked"
    />
    <SettingsSwitch
        v-else-if="kind === 'boolean'"
        v-model="flag"
        :label="def.label"
        :hint="hint"
        :disabled="locked"
    />
    <SettingsNumber
        v-else-if="kind === 'number'"
        v-model="number"
        :label="def.label"
        :hint="hint"
        step="any"
        :disabled="locked"
    />
    <SettingsRow
        v-else-if="multiline"
        :label="def.label"
        :hint="hint || 'One per line.'"
        :for="`qbt-${def.key}`"
        stack
        :disabled="locked"
    >
        <textarea
            :id="`qbt-${def.key}`"
            v-model="text"
            rows="4"
            class="settings-input h-auto w-full py-2 font-mono"
        />
    </SettingsRow>
    <SettingsText
        v-else-if="kind === 'string'"
        v-model="text"
        :label="def.label"
        :hint="hint"
        :disabled="locked"
    />
    <SettingsRow v-else :label="def.label" :hint="hint" :disabled="locked || !json">
        <template v-if="badJson" #hint>
            <span class="text-lava">Not valid JSON: not applied.</span>
        </template>
        <input
            :value="JSON.stringify(value)"
            class="settings-input w-64 max-w-full font-mono"
            :aria-label="`${def.label} (JSON)`"
            @change="onJson(($event.target as HTMLInputElement).value)"
        />
    </SettingsRow>
</template>
