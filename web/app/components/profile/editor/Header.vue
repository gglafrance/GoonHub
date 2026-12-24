<script setup lang="ts">
import type { Profile } from '~/types/profile';

// The profile header in the editor, from the draft: banner, avatar, display name (edited in
// place), bio as it renders. A click on the banner, the avatar or the bio opens their settings
// in the inspector. With `preview` (View as), it is read-only and shows what the server says
// that audience sees (no bio nor banner when the profile is hidden from it).
const props = defineProps<{ preview?: Profile | null }>();
const editor = useProfileEditorContext();

const draft = computed(() => editor.draft.value);
const user = computed(() => editor.state.value.user);
const selected = computed(() => editor.selection.value?.kind === 'identity');
const readonly = computed(() => !!props.preview || !editor.can.value.edit);
const showContent = computed(() => !props.preview || props.preview.visibility.profile);

const counts = computed(() => {
    const p = props.preview;
    if (!p) return [];
    return [
        { label: 'Friends', value: p.counts.friends },
        { label: 'Followers', value: p.counts.followers },
        { label: 'Following', value: p.counts.following },
    ].filter((c) => c.value !== undefined);
});

function setName(e: Event) {
    editor.commit(
        { ...draft.value, display_name: (e.target as HTMLInputElement).value },
        'display_name',
    );
}

function openIdentity() {
    if (!props.preview) editor.select({ kind: 'identity' });
}
</script>

<template>
    <div
        class="glass-panel overflow-hidden transition-shadow"
        :class="selected ? 'ring-lava/50 ring-1' : ''"
    >
        <button
            type="button"
            class="group relative block h-28 w-full bg-gradient-to-br from-white/[0.04]
                to-transparent sm:h-44"
            :class="preview ? 'cursor-default' : ''"
            :disabled="!!preview"
            :aria-label="preview ? undefined : 'Change the banner'"
            @click="openIdentity"
        >
            <ProfileEditorImage v-if="showContent" kind="banner" />
            <div class="from-void/90 absolute inset-0 bg-gradient-to-t via-transparent" />
            <span
                v-if="!preview"
                class="absolute top-2 right-2 flex items-center gap-1 rounded-md bg-black/60 px-2
                    py-1 text-[11px] text-white opacity-100 backdrop-blur transition-opacity
                    md:opacity-0 md:group-hover:opacity-100 md:group-focus-visible:opacity-100"
            >
                <Icon name="heroicons:photo" size="12" />
                Banner
            </span>
        </button>
        <div class="relative px-4 pb-4 sm:px-5">
            <div class="-mt-10 flex flex-col gap-3 sm:-mt-12 sm:flex-row sm:items-end">
                <button
                    type="button"
                    class="group border-border bg-panel ring-void relative h-24 w-24 shrink-0
                        self-start overflow-hidden rounded-full border ring-4 sm:h-28 sm:w-28
                        sm:self-auto"
                    :disabled="!!preview"
                    :aria-label="preview ? undefined : 'Change the avatar'"
                    @click="openIdentity"
                >
                    <ProfileEditorImage kind="avatar" />
                    <span
                        v-if="!preview"
                        class="absolute inset-0 flex items-center justify-center bg-black/50
                            opacity-0 transition-opacity group-hover:opacity-100
                            group-focus-visible:opacity-100"
                    >
                        <Icon name="heroicons:camera" size="20" class="text-white" />
                    </span>
                </button>
                <div class="min-w-0 flex-1">
                    <div class="flex flex-wrap items-center gap-2">
                        <input
                            v-if="!readonly"
                            :value="draft.display_name"
                            :placeholder="user.username"
                            :maxlength="editor.state.value.limits.display_name_max_length"
                            aria-label="Display name"
                            class="focus:border-lava/50 -mx-1 min-w-0 flex-1 rounded-md border
                                border-transparent bg-transparent px-1 text-lg font-semibold
                                text-white outline-none hover:border-white/10 sm:max-w-md"
                            @input="setName"
                        />
                        <h1 v-else class="truncate text-lg font-semibold text-white">
                            {{ draft.display_name.trim() || user.username }}
                        </h1>
                        <SocialRelationshipBadges
                            v-if="preview"
                            :relationship="preview.relationship"
                        />
                    </div>
                    <div class="text-dim mt-0.5 flex flex-wrap gap-x-3 text-[11px]">
                        <span class="font-mono">@{{ user.username }}</span>
                        <span v-if="user.created_at">
                            Member since <UiFormattedDate :datetime="user.created_at" />
                        </span>
                    </div>
                </div>
            </div>
            <template v-if="showContent">
                <button
                    v-if="!preview"
                    type="button"
                    class="mt-3 block w-full max-w-2xl rounded-md border border-dashed
                        border-transparent text-left transition-colors hover:border-white/10"
                    aria-label="Edit the bio"
                    @click="openIdentity"
                >
                    <ProfileBio v-if="draft.bio.trim()" :bio="draft.bio" />
                    <span v-else class="text-dim text-[12px] italic">Add a bio...</span>
                </button>
                <ProfileBio v-else-if="draft.bio.trim()" :bio="draft.bio" class="mt-3 max-w-2xl" />
            </template>
            <div v-if="counts.length" class="mt-3 flex gap-4">
                <span v-for="c in counts" :key="c.label">
                    <span class="text-sm font-semibold text-white">{{ c.value }}</span>
                    <span class="text-dim ml-1 text-[11px]">{{ c.label }}</span>
                </span>
            </div>
        </div>
    </div>
</template>
