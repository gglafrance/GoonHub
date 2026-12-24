<script setup lang="ts">
// Invisible mode (presence): appear offline to everyone.
const presenceStore = usePresenceStore();
const invisible = ref(false);
const saved = ref(false);
const loading = ref(true);

onMounted(async () => {
    try {
        saved.value = (await useApiPresence().getPresenceSettings()).invisible;
        invisible.value = saved.value;
    } catch {
        // stays visible in the form; saving tells if the server is reachable
    } finally {
        loading.value = false;
    }
});

useSettingsForm({
    dirty: () => invisible.value !== saved.value,
    save: async () => {
        await presenceStore.setInvisible(invisible.value);
        saved.value = invisible.value;
    },
    discard: () => (invisible.value = saved.value),
});
</script>

<template>
    <SettingsSwitch
        v-model="invisible"
        label="Invisible"
        hint="You appear offline to everyone, and nobody sees what you watch."
        :disabled="loading"
    />
</template>
