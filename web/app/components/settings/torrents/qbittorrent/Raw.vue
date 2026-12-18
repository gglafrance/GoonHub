<script setup lang="ts">
// Raw editor of the qBittorrent preferences not in the curated groups (searchable), and the
// write-only secret keys.
const props = defineProps<{
    draft: Record<string, unknown>;
    locked: Set<string>;
    secretKeys: string[];
}>();
const secrets = defineModel<Record<string, string>>('secrets', { required: true });
const emit = defineEmits<{ update: [key: string, value: unknown] }>();

const search = ref('');
const open = ref(false);
const keys = computed(() => {
    const q = search.value.trim().toLowerCase();
    return Object.keys(props.draft)
        .filter((k) => !CURATED_PREFERENCE_KEYS.has(k) && (!q || k.toLowerCase().includes(q)))
        .sort();
});

/** Parses a raw value of a JSON-typed key; keeps the text when it is not JSON. */
function onJson(key: string, text: string) {
    try {
        emit('update', key, JSON.parse(text));
    } catch {
        // invalid JSON: not applied
    }
}
</script>

<template>
    <div class="glass-panel p-5">
        <button
            type="button"
            class="flex w-full items-center justify-between text-sm font-semibold text-white"
            @click="open = !open"
        >
            All other preferences
            <Icon :name="open ? 'heroicons:chevron-up' : 'heroicons:chevron-down'" size="14" />
        </button>
        <div v-if="open" class="mt-3 space-y-2">
            <input
                v-model="search"
                type="search"
                placeholder="Search a key"
                class="border-border bg-surface w-full rounded-md border px-2 py-1 text-xs
                    text-white outline-none"
            />
            <div v-for="k in keys" :key="k" class="flex items-center gap-2 text-xs">
                <span class="text-muted w-64 shrink-0 truncate font-mono text-[11px]" :title="k">
                    {{ k }}
                </span>
                <SettingsTorrentsQbittorrentField
                    class="flex-1"
                    :def="{ key: k, label: '' }"
                    :value="draft[k]"
                    :locked="locked.has(k)"
                    @update="emit('update', k, $event)"
                />
                <input
                    v-if="preferenceKind(draft[k]) === 'json' && !locked.has(k)"
                    :value="JSON.stringify(draft[k])"
                    class="border-border bg-surface w-48 rounded-md border px-2 py-1 font-mono
                        text-[11px] text-white outline-none"
                    aria-label="JSON value"
                    @change="onJson(k, ($event.target as HTMLInputElement).value)"
                />
            </div>
            <div v-if="secretKeys.length" class="border-border mt-3 border-t pt-3">
                <p class="text-dim mb-2 text-[11px]">
                    Secrets are never shown; type a value to replace one.
                </p>
                <div v-for="k in secretKeys" :key="k" class="mb-1.5 flex items-center gap-2">
                    <span class="text-muted w-64 shrink-0 truncate font-mono text-[11px]">{{
                        k
                    }}</span>
                    <input
                        :value="secrets[k] ?? ''"
                        type="password"
                        autocomplete="new-password"
                        placeholder="Unchanged"
                        :disabled="locked.has(k)"
                        class="border-border bg-surface flex-1 rounded-md border px-2 py-1 text-xs
                            text-white outline-none"
                        @input="
                            secrets = {
                                ...secrets,
                                [k]: ($event.target as HTMLInputElement).value,
                            }
                        "
                    />
                </div>
            </div>
        </div>
    </div>
</template>
