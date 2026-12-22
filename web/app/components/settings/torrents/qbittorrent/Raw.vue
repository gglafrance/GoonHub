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
</script>

<template>
    <div class="space-y-9">
        <SettingsSection
            v-if="secretKeys.length"
            title="Secrets"
            description="Never shown. Type a value to replace one."
        >
            <SettingsText
                v-for="k in secretKeys"
                :key="k"
                :model-value="secrets[k] ?? ''"
                :label="k"
                type="password"
                autocomplete="new-password"
                placeholder="Unchanged"
                :disabled="locked.has(k)"
                @update:model-value="secrets = { ...secrets, [k]: $event }"
            />
        </SettingsSection>
        <SettingsSection
            title="All other preferences"
            description="Under the names qBittorrent gives them."
        >
            <template #actions>
                <button
                    type="button"
                    class="settings-button"
                    :aria-expanded="open"
                    @click="open = !open"
                >
                    {{ open ? 'Hide' : 'Show' }}
                </button>
            </template>
            <div class="px-4 py-3.5 sm:px-5">
                <input
                    v-model="search"
                    type="search"
                    placeholder="Search a key"
                    aria-label="Search a key"
                    class="settings-input w-full"
                    @focus="open = true"
                />
            </div>
            <template v-if="open">
                <SettingsTorrentsQbittorrentField
                    v-for="k in keys"
                    :key="k"
                    :def="{ key: k, label: k }"
                    :value="draft[k]"
                    :locked="locked.has(k)"
                    json
                    @update="emit('update', k, $event)"
                />
                <p v-if="!keys.length" class="text-dim px-5 py-6 text-center text-[13px]">
                    No key matches.
                </p>
            </template>
        </SettingsSection>
    </div>
</template>
