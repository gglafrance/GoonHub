<script setup lang="ts">
import type { Profile, ProfilePreviewBody } from '~/types/profile';

// "View as": the draft as an audience sees it, computed by the server with the same rules as
// the real page (POST /profiles/me/preview with the unsaved tabs and privacy choices): which
// tabs and blocks they get, the "Private" placeholders, what stays hidden. Read-only; the tabs
// of the preview can be browsed.
const editor = useProfileEditorContext();
const api = useApiProfiles();

const preview = ref<Profile | null>(null);
const loading = ref(false);
const error = ref('');
const tab = ref(editor.activeTab.value);

const LABELS: Record<string, string> = {
    public: 'everyone',
    followers: 'your followers',
    mutuals: 'your mutuals',
    friends: 'your friends',
};

const body = computed<ProfilePreviewBody>(() => {
    const changes = editor.changes.value.body;
    return {
        tab: tab.value,
        view_as: editor.viewAs.value,
        tabs: changes.tabs,
        privacy: changes.privacy,
    };
});

let seq = 0;
async function load() {
    const n = ++seq;
    loading.value = true;
    error.value = '';
    try {
        const res = await api.previewProfile(body.value);
        if (n === seq) preview.value = res;
    } catch (e: unknown) {
        if (n === seq) error.value = e instanceof Error ? e.message : 'The preview failed';
    } finally {
        if (n === seq) loading.value = false;
    }
}

let timer: ReturnType<typeof setTimeout> | null = null;
watch(
    () => JSON.stringify(body.value),
    () => {
        if (timer) clearTimeout(timer);
        timer = setTimeout(load, 150);
    },
    { immediate: true },
);
onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
});

const listKinds = ['likes', 'ratings', 'jizz'];
const current = computed(() => preview.value?.tabs.find((t) => t.id === preview.value?.tab));
</script>

<template>
    <div class="space-y-4">
        <div
            class="border-lava/30 bg-lava/5 flex flex-wrap items-center gap-2 rounded-lg border px-3
                py-2 text-[11px] text-white"
        >
            <Icon name="heroicons:eye" size="14" class="text-lava" />
            <span>
                Your profile as {{ LABELS[editor.viewAs.value] }} see it, with your unsaved changes.
            </span>
            <LoadingSpinner v-if="loading" class="ml-auto !h-3.5 !w-3.5" />
        </div>
        <div
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </div>
        <template v-if="preview">
            <ProfileEditorHeader :preview="preview" />
            <template v-if="preview.visibility.profile">
                <nav
                    v-if="preview.tabs.length > 1"
                    class="border-border border-b"
                    aria-label="Tabs of the preview"
                >
                    <div class="scrollbar-none -mb-px flex gap-1 overflow-x-auto">
                        <button
                            v-for="t in preview.tabs"
                            :key="t.id"
                            type="button"
                            class="flex shrink-0 items-center gap-1.5 border-b-2 px-3 py-2 text-xs
                                font-medium transition-colors"
                            :class="
                                preview.tab === t.id
                                    ? 'border-lava text-lava'
                                    : 'text-dim border-transparent hover:text-white'
                            "
                            @click="tab = t.id"
                        >
                            <Icon :name="t.icon || 'heroicons:squares-2x2'" size="14" />
                            {{ t.title }}
                        </button>
                    </div>
                </nav>
                <div
                    v-if="preview.tab_missing"
                    class="glass-panel text-dim flex items-center justify-center gap-1.5 p-8
                        text-xs"
                >
                    <Icon name="heroicons:lock-closed" size="13" />
                    They do not see this tab.
                </div>
                <div
                    v-else-if="current && listKinds.includes(current.kind)"
                    class="glass-panel text-dim p-6 text-center text-xs"
                >
                    They can open this list.
                </div>
                <div v-else class="pointer-events-none" inert>
                    <ProfileSections :sections="preview.sections" :owner="false" />
                </div>
            </template>
            <div v-else class="glass-panel text-dim p-8 text-center text-xs">
                <Icon name="heroicons:lock-closed" size="20" class="mb-2" />
                <p>They only see your name and avatar: your profile is private for them.</p>
            </div>
        </template>
    </div>
</template>
