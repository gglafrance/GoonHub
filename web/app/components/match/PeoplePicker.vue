<script setup lang="ts">
import type { SwipeCandidate, SwipeUser } from '~/types/swipe';

// Chooses who swipes too: friends first, anybody when searching (swipe:invite_any_user). People
// who cannot be invited say why.
const props = defineProps<{ max: number; sessionId?: string; preselect?: number | null }>();
const selected = defineModel<SwipeUser[]>({ required: true });

const api = useApiSwipe();
const perms = useMyPermissions();

const query = ref('');
const candidates = ref<SwipeCandidate[]>([]);
const loading = ref(true);
const error = ref('');
let timer: ReturnType<typeof setTimeout> | null = null;
let seq = 0;

const ids = computed(() => new Set(selected.value.map((u) => u.id)));
const full = computed(() => selected.value.length >= props.max);

async function load() {
    const mine = ++seq;
    loading.value = true;
    try {
        const list = await api.fetchCandidates(query.value.trim(), props.sessionId);
        if (mine !== seq) return;
        candidates.value = list;
        error.value = '';
    } catch (e: unknown) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to load people';
    } finally {
        if (mine === seq) loading.value = false;
    }
}

function toggle(c: SwipeCandidate) {
    if (ids.value.has(c.id)) selected.value = selected.value.filter((u) => u.id !== c.id);
    else if (c.can_invite && !full.value) selected.value = [...selected.value, c];
}

watch(query, () => {
    if (timer) clearTimeout(timer);
    timer = setTimeout(load, 250);
});
onMounted(async () => {
    await load();
    const wanted = candidates.value.find((c) => c.id === props.preselect);
    if (wanted && !ids.value.has(wanted.id)) toggle(wanted);
});
onBeforeUnmount(() => {
    if (timer) clearTimeout(timer);
});
</script>

<template>
    <div class="space-y-2">
        <input
            v-model="query"
            type="search"
            :placeholder="
                perms.has('swipe:invite_any_user') ? 'Search friends and users' : 'Search friends'
            "
            aria-label="Search people"
            class="border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5
                py-2 text-xs text-white outline-none placeholder:text-white/30"
        />
        <div v-if="selected.length" class="flex flex-wrap gap-1.5">
            <button
                v-for="u in selected"
                :key="u.id"
                type="button"
                class="bg-lava/15 text-lava flex items-center gap-1 rounded-full px-2.5 py-1
                    text-[11px] font-medium"
                :aria-label="`Remove ${swipeUserName(u)}`"
                @click="selected = selected.filter((x) => x.id !== u.id)"
            >
                {{ swipeUserName(u) }}
                <Icon name="heroicons:x-mark" size="11" />
            </button>
        </div>
        <p v-if="full" class="text-dim text-[11px]">That is the most people for a session.</p>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
        <div class="max-h-64 overflow-y-auto">
            <div v-if="loading && !candidates.length" class="flex justify-center py-4">
                <LoadingSpinner />
            </div>
            <p v-else-if="!candidates.length" class="text-dim py-4 text-center text-[11px]">
                {{ query ? 'Nobody found.' : 'No friend yet: add some from the Friends page.' }}
            </p>
            <button
                v-for="c in candidates"
                :key="c.id"
                type="button"
                class="flex w-full items-center gap-2.5 rounded-md px-2 py-2 text-left"
                :class="c.can_invite ? 'hover:bg-white/[0.04]' : 'opacity-50'"
                :disabled="!c.can_invite || (full && !ids.has(c.id))"
                :aria-pressed="ids.has(c.id)"
                @click="toggle(c)"
            >
                <SocialUserAvatar
                    :username="c.username"
                    :display-name="c.display_name"
                    :user-id="c.id"
                    :avatar-version="c.avatar_version"
                    size="xs"
                />
                <span class="min-w-0 flex-1 truncate text-xs text-white">
                    {{ swipeUserName(c) }}
                    <span v-if="!c.friend" class="text-dim ml-1 text-[10px]">not a friend</span>
                </span>
                <span v-if="!c.can_invite" class="text-dim shrink-0 text-[10px]">
                    {{ swipeBlockerLabel(c.reason) }}
                </span>
                <Icon
                    v-else
                    :name="ids.has(c.id) ? 'heroicons:check-circle-solid' : 'heroicons:plus-circle'"
                    size="18"
                    :class="ids.has(c.id) ? 'text-lava' : 'text-dim'"
                />
            </button>
        </div>
    </div>
</template>
