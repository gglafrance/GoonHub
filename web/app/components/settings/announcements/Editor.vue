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

const inputClass = `border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20 w-full
    rounded-lg border px-3 py-2 text-sm text-white transition-all focus:ring-1 focus:outline-none`;
</script>

<template>
    <form class="space-y-3" @submit.prevent="submit">
        <div>
            <div class="mb-1 flex items-center justify-between">
                <label for="announcement-title" class="text-dim text-[11px] font-medium">
                    Title
                </label>
                <span
                    class="font-mono text-[10px]"
                    :class="titleLength > MAX_ANNOUNCEMENT_TITLE_LENGTH ? 'text-lava' : 'text-dim'"
                >
                    {{ titleLength }}/{{ MAX_ANNOUNCEMENT_TITLE_LENGTH }}
                </span>
            </div>
            <input
                id="announcement-title"
                v-model="title"
                type="text"
                :class="inputClass"
                placeholder="Maintenance tonight"
                autocomplete="off"
            />
        </div>

        <div>
            <div class="mb-1 flex items-center justify-between gap-2">
                <label for="announcement-body" class="text-dim text-[11px] font-medium">
                    Text
                </label>
                <div class="flex items-center gap-2">
                    <span
                        class="font-mono text-[10px]"
                        :class="
                            bodyLength > MAX_ANNOUNCEMENT_BODY_LENGTH ? 'text-lava' : 'text-dim'
                        "
                    >
                        {{ bodyLength }}/{{ MAX_ANNOUNCEMENT_BODY_LENGTH }}
                    </span>
                    <div class="border-border bg-void/50 flex rounded-md border p-0.5">
                        <button
                            v-for="mode in [false, true]"
                            :key="String(mode)"
                            type="button"
                            class="rounded px-2 py-0.5 text-[10px] font-medium transition-all"
                            :class="
                                preview === mode
                                    ? 'bg-lava/15 text-lava'
                                    : 'text-dim hover:text-white'
                            "
                            @click="preview = mode"
                        >
                            {{ mode ? 'Preview' : 'Write' }}
                        </button>
                    </div>
                </div>
            </div>
            <textarea
                v-show="!preview"
                id="announcement-body"
                v-model="body"
                rows="6"
                :class="[inputClass, 'min-h-28 resize-y font-mono text-xs leading-relaxed']"
                placeholder="**Bold**, *italic*, `code`, [a link](/playlists) and - lists"
            />
            <div v-if="preview">
                <WhatsNewAnnouncement :announcement="previewAnnouncement" />
            </div>
            <p class="text-dim mt-1 text-[11px]">
                Supports **bold**, *italic*, `code`, [links](/path) and lists starting with "- ".
                HTML is shown as text.
            </p>
        </div>

        <div class="flex justify-end gap-2">
            <button
                v-if="announcement"
                type="button"
                class="border-border hover:bg-surface-hover rounded-lg border px-3 py-1.5 text-xs
                    text-white transition-colors"
                @click="emit('cancel')"
            >
                Cancel
            </button>
            <button
                type="submit"
                :disabled="!valid || saving"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white transition-colors disabled:cursor-not-allowed disabled:opacity-40"
            >
                {{ announcement ? 'Save' : 'Publish to everyone' }}
            </button>
        </div>
    </form>
</template>
