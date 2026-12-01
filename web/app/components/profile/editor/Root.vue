<script setup lang="ts">
import type { Profile, ProfileEdit } from '~/types/profile';

// Edit mode of the owner's profile (?edit=1, docs/PROFILES.md "Editor"): loads the edit state,
// then the workspace edits the profile in place. Emits saved (the page reloads the profile) and
// exit (leave the edit mode; the workspace guards unsaved changes).
const props = defineProps<{ profile: Profile }>();
const emit = defineEmits<{ saved: []; exit: [] }>();

const api = useApiProfiles();
const state = ref<ProfileEdit | null>(null);
const error = ref('');

const tab = computed(() => props.profile.tab || 'profile');
const seed = computed(() => props.profile.sections.flatMap((s) => s.columns.flat()));

onMounted(async () => {
    try {
        state.value = await api.getMyProfile();
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to load your profile';
    }
});
</script>

<template>
    <div
        v-if="error"
        class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
    >
        {{ error }}
    </div>
    <div v-else-if="!state" class="flex justify-center py-12"><LoadingSpinner /></div>
    <ProfileEditorWorkspace
        v-else
        :state="state"
        :tab="tab"
        :seed="seed"
        @saved="emit('saved')"
        @exit="emit('exit')"
    />
</template>
