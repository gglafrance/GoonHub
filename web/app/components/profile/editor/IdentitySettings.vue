<script setup lang="ts">
import type { ImageCrop } from '~/types/profile';
import type { Audience } from '~/types/social';

// Name, bio and images of the draft: the display name, the bio (with its rendering: line
// breaks, clickable links), the avatar and the banner (picked, cropped, shown at once in the
// header, uploaded on save; or removed; or a favorite video as the banner), and who can see
// the profile page.
const editor = useProfileEditorContext();

const draft = computed(() => editor.draft.value);
const limits = computed(() => editor.state.value.limits);
const canEdit = computed(() => editor.can.value.edit);
const canUpload = computed(() => editor.can.value.upload);
const bioLength = computed(() => Array.from(draft.value.bio).length);
const maxMB = computed(() => Math.round(limits.value.max_upload_bytes / 1048576));
const error = ref('');

const fileInput = ref<HTMLInputElement | null>(null);
const cropping = ref<{ kind: 'avatar' | 'banner'; file: File } | null>(null);
let pickKind: 'avatar' | 'banner' = 'avatar';

function pick(kind: 'avatar' | 'banner') {
    pickKind = kind;
    fileInput.value?.click();
}

function onFile(e: Event) {
    const input = e.target as HTMLInputElement;
    const file = input.files?.[0];
    input.value = '';
    if (!file) return;
    if (file.size > limits.value.max_upload_bytes) {
        error.value = `The image is larger than ${maxMB.value} MB`;
        return;
    }
    error.value = '';
    cropping.value = { kind: pickKind, file };
}

function onCrop(crop: ImageCrop, natural: { width: number; height: number }) {
    const job = cropping.value;
    cropping.value = null;
    if (!job) return;
    const pending = { file: job.file, url: editor.objectUrl(job.file), crop, natural };
    const d = editor.draft.value;
    if (job.kind === 'avatar') {
        editor.commit({ ...d, avatar: { ...d.avatar, pending } });
    } else {
        editor.commit({ ...d, banner: { ...d.banner, type: 'upload', pending } });
    }
    editor.announce(`New ${job.kind} ready, it is uploaded when you save.`);
}

function removeAvatar() {
    const d = editor.draft.value;
    editor.commit({
        ...d,
        avatar: { version: d.avatar.pending ? d.avatar.version : 0, pending: null },
    });
}

function removeBanner() {
    const d = editor.draft.value;
    if (d.banner.pending) {
        editor.commit({ ...d, banner: { ...editor.saved.value.banner } });
        return;
    }
    editor.commit({
        ...d,
        banner: { type: 'none', version: 0, pending: null },
    });
}

function sceneBanner(id: number) {
    const d = editor.draft.value;
    editor.commit({ ...d, banner: { type: 'scene', scene_id: id, version: 0, pending: null } });
}

function setText(key: 'display_name' | 'bio', e: Event) {
    editor.commit(
        {
            ...editor.draft.value,
            [key]: (e.target as HTMLInputElement | HTMLTextAreaElement).value,
        },
        key,
    );
}

// Who can see the profile page (the profile privacy item)
const profileItem = computed(() =>
    editor.state.value.privacy.items.find((i) => i.key === 'profile'),
);
const audienceOptions = computed(() =>
    editor.state.value.privacy.audiences.map((a) => ({
        value: a.value,
        label: a.value === profileItem.value?.default ? `${a.label} (default)` : a.label,
    })),
);
function setProfileAudience(value: string | number) {
    const d = editor.draft.value;
    editor.commit({ ...d, privacy: { ...d.privacy, profile: String(value) as Audience } });
}

const hasAvatar = computed(() => draft.value.avatar.version > 0 || !!draft.value.avatar.pending);
const input =
    'border-border focus:border-lava/50 w-full rounded-md border bg-white/[0.03] px-2.5 py-1.5 text-xs text-white outline-none disabled:opacity-50';
const button =
    'border-border hover:border-lava/40 rounded-md border px-2.5 py-1 text-[11px] text-white transition-colors disabled:opacity-40';
</script>

<template>
    <div class="space-y-4">
        <input
            ref="fileInput"
            type="file"
            accept="image/jpeg,image/png,image/gif"
            hidden
            @change="onFile"
        />
        <label class="text-dim block space-y-1 text-[11px]">
            <span>Display name</span>
            <input
                :value="draft.display_name"
                :placeholder="editor.state.value.user.username"
                :maxlength="limits.display_name_max_length"
                :disabled="!canEdit"
                :class="input"
                @input="setText('display_name', $event)"
            />
        </label>
        <label class="text-dim block space-y-1 text-[11px]">
            <span class="flex justify-between">
                <span>Bio</span>
                <span
                    class="font-mono"
                    :class="bioLength > limits.bio_max_length ? 'text-lava' : ''"
                >
                    {{ bioLength }}/{{ limits.bio_max_length }}
                </span>
            </span>
            <textarea
                :value="draft.bio"
                rows="5"
                :disabled="!canEdit"
                placeholder="A few words about you. Links (https://...) are clickable."
                :class="[input, 'resize-y']"
                @input="setText('bio', $event)"
            />
        </label>
        <div v-if="draft.bio.trim()" class="space-y-1">
            <div class="text-dim text-[10px] tracking-wider uppercase">Preview</div>
            <div class="border-border rounded-md border bg-black/30 px-2.5 py-2">
                <ProfileBio :bio="draft.bio" />
            </div>
        </div>

        <div class="space-y-1.5">
            <div class="text-[11px] font-medium text-white">Avatar</div>
            <div class="flex items-center gap-3">
                <div
                    class="border-border bg-panel h-14 w-14 shrink-0 overflow-hidden rounded-full
                        border"
                >
                    <ProfileEditorImage kind="avatar" />
                </div>
                <div class="flex flex-wrap gap-2">
                    <button v-if="canUpload" type="button" :class="button" @click="pick('avatar')">
                        {{ hasAvatar ? 'Change' : 'Upload' }}
                    </button>
                    <button v-if="hasAvatar" type="button" :class="button" @click="removeAvatar">
                        {{ draft.avatar.pending ? 'Cancel' : 'Remove' }}
                    </button>
                </div>
            </div>
        </div>

        <div class="space-y-1.5">
            <div class="text-[11px] font-medium text-white">Banner</div>
            <div
                class="border-border aspect-[3/1] w-full overflow-hidden rounded-lg border
                    bg-white/[0.02]"
            >
                <ProfileEditorImage kind="banner" />
            </div>
            <div class="flex flex-wrap gap-2">
                <button v-if="canUpload" type="button" :class="button" @click="pick('banner')">
                    Upload
                </button>
                <button
                    v-if="draft.banner.type !== 'none'"
                    type="button"
                    :class="button"
                    @click="removeBanner"
                >
                    {{ draft.banner.pending ? 'Cancel' : 'Remove' }}
                </button>
            </div>
            <div
                v-if="canEdit && editor.can.value.scenes && draft.favorite_scenes.length"
                class="space-y-1"
            >
                <div class="text-dim text-[10px]">Or use a favorite video:</div>
                <div class="flex flex-wrap gap-2">
                    <button
                        v-for="scene in draft.favorite_scenes"
                        :key="scene.id"
                        type="button"
                        class="border-border hover:border-lava/50 h-10 w-18 overflow-hidden rounded
                            border transition-colors"
                        :class="
                            draft.banner.type === 'scene' && draft.banner.scene_id === scene.id
                                ? 'border-lava'
                                : ''
                        "
                        :title="scene.title"
                        :aria-label="`Use ${scene.title || 'this video'} as the banner`"
                        @click="sceneBanner(scene.id)"
                    >
                        <img
                            :src="`/thumbnails/${scene.id}?size=sm`"
                            alt=""
                            class="h-full w-full object-cover"
                        />
                    </button>
                </div>
            </div>
            <p class="text-dim text-[10px]">
                JPEG, PNG or GIF, up to {{ maxMB }} MB. New images are uploaded when you save.
            </p>
        </div>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>

        <label v-if="profileItem" class="text-dim block space-y-1 text-[11px]">
            <span>Who can see your profile page</span>
            <UiSelectMenu
                :model-value="draft.privacy.profile ?? profileItem.audience"
                :options="audienceOptions"
                @update:model-value="setProfileAudience"
            />
            <span class="block text-[10px]">
                Your name and avatar stay visible to every signed-in user.
            </span>
        </label>

        <ProfileEditImageCropper
            :visible="!!cropping"
            :file="cropping?.file ?? null"
            :aspect="cropping?.kind === 'banner' ? 3 : 1"
            :title="cropping?.kind === 'banner' ? 'Crop the banner' : 'Crop the avatar'"
            confirm-label="Use"
            @close="cropping = null"
            @confirm="onCrop"
        />
    </div>
</template>
