<script setup lang="ts">
// The avatar or the banner of the draft: a picked image shown with its crop (live preview of
// the upload), else the saved image, else the initials or an empty banner.
const props = defineProps<{ kind: 'avatar' | 'banner' }>();
const editor = useProfileEditorContext();

const draft = computed(() => editor.draft.value);
const user = computed(() => editor.state.value.user);

const pending = computed(() =>
    props.kind === 'avatar' ? draft.value.avatar.pending : draft.value.banner.pending,
);
const cropStyle = computed(() =>
    pending.value ? cropPreviewStyle(pending.value.natural, pending.value.crop) : null,
);

const src = computed(() => {
    if (props.kind === 'avatar') {
        return avatarUrl(user.value.id, draft.value.avatar.version, 'lg');
    }
    const b = draft.value.banner;
    if (b.type === 'scene' && b.scene_id) return `/thumbnails/${b.scene_id}?size=lg`;
    if (b.type === 'upload' && b.version) return editor.saved.value.banner.url ?? null;
    return null;
});

const initials = computed(() =>
    avatarInitials(draft.value.display_name.trim() || user.value.username),
);
</script>

<template>
    <div class="relative h-full w-full overflow-hidden">
        <img
            v-if="pending && cropStyle"
            :src="pending.url"
            alt=""
            draggable="false"
            class="absolute max-w-none"
            :style="cropStyle"
        />
        <img
            v-else-if="src"
            :src="src"
            alt=""
            draggable="false"
            class="h-full w-full object-cover"
        />
        <div
            v-else-if="kind === 'avatar'"
            class="flex h-full w-full items-center justify-center text-3xl font-semibold text-white"
        >
            {{ initials }}
        </div>
    </div>
</template>
