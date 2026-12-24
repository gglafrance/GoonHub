<script setup lang="ts">
// Settings > General > Search (settings:manage): limit of the results and the index itself.
const { triggerReindex, getSearchConfig, updateSearchConfig } = useApiAdmin();
const { message, error, clearMessages, setMessage, setError } = useSettingsMessage();

const { form, loadError } = useSettingsObject<{ max_total_hits: number }>({
    load: async () => ({ max_total_hits: (await getSearchConfig()).max_total_hits }),
    save: async (v) => {
        await updateSearchConfig(v);
        return v;
    },
});

const rebuilding = ref(false);
const rebuild = async () => {
    clearMessages();
    rebuilding.value = true;
    try {
        await triggerReindex();
        setMessage('The index is being rebuilt. This may take a few minutes.');
    } catch (e: unknown) {
        setError(e, 'The index could not be rebuilt');
    } finally {
        rebuilding.value = false;
    }
};
</script>

<template>
    <div class="space-y-9">
        <SettingsNotice v-if="loadError" tone="error" :message="loadError" />
        <SettingsLoading v-else-if="!form" :rows="1" />
        <SettingsSection v-else title="Results">
            <SettingsNumber
                v-model="form.max_total_hits"
                label="Most results of a search"
                hint="Keep it above the number of videos of the library, or the last ones can't be reached."
                :min="1000"
            />
        </SettingsSection>

        <SettingsSection title="Index">
            <SettingsRow
                label="Rebuild the search index"
                hint="When results are missing or out of date. Videos, actors, tags and view counts are read again."
            >
                <button
                    type="button"
                    class="settings-button"
                    :disabled="rebuilding"
                    @click="rebuild"
                >
                    <Icon
                        name="heroicons:arrow-path"
                        size="15"
                        :class="{ 'animate-spin': rebuilding }"
                    />
                    {{ rebuilding ? 'Rebuilding...' : 'Rebuild' }}
                </button>
            </SettingsRow>
        </SettingsSection>
        <SettingsNotice v-if="message" tone="success" :message="message" />
        <SettingsNotice v-if="error" tone="error" :message="error" />
    </div>
</template>
