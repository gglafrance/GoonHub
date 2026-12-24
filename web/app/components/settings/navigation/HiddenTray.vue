<script setup lang="ts">
// Items the user hid: drop an item here to hide it (not the required ones).
const editor = useNavLayoutEditorContext();
</script>

<template>
    <section class="p-4 sm:px-5">
        <h4 class="mb-2 text-[13px] font-medium text-white">Hidden</h4>
        <SettingsNavigationEntryList
            :loc="{ kind: 'hidden' }"
            :entries="editor.draft.value.hidden"
            label="Hidden items"
            empty-label="Drop an item here to hide it. The logo, Settings and Logout always stay."
        />
    </section>
</template>
