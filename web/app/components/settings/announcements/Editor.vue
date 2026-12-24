<script setup lang="ts">
import type { Announcement, AnnouncementInput } from '~/types/whatsNew';

// Form of an announcement (new, or editing an existing one): title, text with the small
// markdown subset, and a live preview rendered exactly like the What's new window.
const props = defineProps<{
    /** The announcement being edited; none: a new one */
    announcement?: Announcement | null;
    saving?: boolean;
}>();
const emit = defineEmits<{ submit: [input: AnnouncementInput]; cancel: [] }>();

const title = ref(props.announcement?.title ?? '');
const body = ref(props.announcement?.body ?? '');
const preview = ref(false);

watch(
    () => props.announcement,
    (a) => {
        title.value = a?.title ?? '';
        body.value = a?.body ?? '';
    },
);

const titleLength = computed(() => [...title.value.trim()].length);
const bodyLength = computed(() => [...body.value].length);
const valid = computed(
    () =>
        titleLength.value > 0 &&
        titleLength.value <= MAX_ANNOUNCEMENT_TITLE_LENGTH &&
        bodyLength.value <= MAX_ANNOUNCEMENT_BODY_LENGTH,
);

// What the window will show
const previewAnnouncement = computed<Announcement>(() => ({
    id: props.announcement?.id ?? 0,
    key: '',
    title: title.value.trim() || 'Title',
    body: body.value,
    author: props.announcement?.author ?? '',
    created_at: props.announcement?.created_at ?? new Date().toISOString(),
    updated_at: props.announcement?.created_at ?? new Date().toISOString(),
    unread: false,
    can_edit: false,
}));

function submit() {
    if (!valid.value || props.saving) return;
    emit('submit', { title: title.value.trim(), body: body.value });
}

/** Clears the form after a new announcement was published. */
function reset() {
    title.value = '';
    body.value = '';
    preview.value = false;
}
defineExpose({ reset });
</script>

<template>
    <form class="space-y-4" @submit.prevent="submit">
        <div>
            <div class="mb-1.5 flex items-center justify-between">
                <label for="announcement-title" class="text-sm font-medium text-white">
                    Title
                </label>
                <span
                    class="text-xs tabular-nums"
                    :class="titleLength > MAX_ANNOUNCEMENT_TITLE_LENGTH ? 'text-lava' : 'text-dim'"
                >
                    {{ titleLength }}/{{ MAX_ANNOUNCEMENT_TITLE_LENGTH }}
                </span>
            </div>
            <input
                id="announcement-title"
                v-model="title"
                type="text"
                class="settings-input w-full"
                placeholder="Maintenance tonight"
                autocomplete="off"
            />
        </div>

        <div>
            <div class="mb-1.5 flex items-center justify-between gap-2">
                <label for="announcement-body" class="text-sm font-medium text-white"> Text </label>
                <div class="flex items-center gap-2">
                    <span
                        class="text-xs tabular-nums"
                        :class="
                            bodyLength > MAX_ANNOUNCEMENT_BODY_LENGTH ? 'text-lava' : 'text-dim'
                        "
                    >
                        {{ bodyLength }}/{{ MAX_ANNOUNCEMENT_BODY_LENGTH }}
                    </span>
                    <UiSegmented
                        v-model="preview"
                        label="Write or preview"
                        :options="[
                            { value: false, label: 'Write' },
                            { value: true, label: 'Preview' },
                        ]"
                    />
                </div>
            </div>
            <textarea
                v-show="!preview"
                id="announcement-body"
                v-model="body"
                rows="6"
                class="settings-input h-auto min-h-28 w-full resize-y py-2 leading-relaxed"
                placeholder="**Bold**, *italic*, `code`, [a link](/playlists) and - lists"
            />
            <div v-if="preview">
                <WhatsNewAnnouncement :announcement="previewAnnouncement" />
            </div>
            <p class="text-dim mt-1 text-[13px]">
                Supports **bold**, *italic*, `code`, [links](/path) and lists starting with "- ".
                HTML is shown as text.
            </p>
        </div>

        <div class="flex justify-end gap-2">
            <button
                v-if="announcement"
                type="button"
                class="settings-button"
                @click="emit('cancel')"
            >
                Cancel
            </button>
            <button type="submit" :disabled="!valid || saving" class="settings-button-primary">
                {{ announcement ? 'Save' : 'Publish to everyone' }}
            </button>
        </div>
    </form>
</template>
