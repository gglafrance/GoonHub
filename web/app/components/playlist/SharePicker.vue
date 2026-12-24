<script setup lang="ts">
import type { PlaylistShareUser } from '~/types/playlist';

// Friends the playlist is shared with by name: they see it whatever its visibility, while they
// stay friends (docs/PLAYLISTS.md). `initial` names the users already selected (a former
// friend is listed until removed).
const props = defineProps<{ initial: PlaylistShareUser[] }>();
const selected = defineModel<number[]>({ required: true });

const authStore = useAuthStore();
const social = useApiSocial();

const friends = ref<PlaylistShareUser[]>([]);
const loading = ref(true);
const query = ref('');

onMounted(async () => {
    const me = authStore.user?.username;
    try {
        if (me) {
            const page = await social.listRelations(me, 'friends', 1, 100);
            friends.value = page.data.map((u) => ({ id: u.id, username: u.username }));
        }
    } catch {
        friends.value = [];
    } finally {
        loading.value = false;
    }
});

// Friends first, then the selected users who are not friends anymore
const candidates = computed(() => {
    const seen = new Set(friends.value.map((f) => f.id));
    const all = [...friends.value, ...props.initial.filter((u) => !seen.has(u.id))];
    const q = query.value.trim().toLowerCase();
    return q ? all.filter((u) => u.username.toLowerCase().includes(q)) : all;
});
const isFriend = (id: number) => friends.value.some((f) => f.id === id);

const toggle = (id: number) => {
    const i = selected.value.indexOf(id);
    if (i === -1) selected.value = [...selected.value, id];
    else selected.value = selected.value.filter((x) => x !== id);
};
</script>

<template>
    <div>
        <input
            v-if="friends.length > 8"
            v-model="query"
            type="text"
            placeholder="Filter friends..."
            class="border-border bg-void/80 focus:border-lava/40 mb-2 w-full rounded-lg border px-3
                py-1.5 text-xs text-white placeholder-white/30 transition-all focus:outline-none"
        />
        <div v-if="loading" class="text-dim text-[11px]">Loading friends...</div>
        <p v-else-if="candidates.length === 0" class="text-dim text-[11px]">
            {{ query ? 'No friend matches.' : 'You have no friends to share with yet.' }}
        </p>
        <div v-else class="flex max-h-28 flex-wrap gap-1.5 overflow-y-auto">
            <button
                v-for="u in candidates"
                :key="u.id"
                type="button"
                class="flex items-center gap-1 rounded-md border px-2 py-0.5 text-[11px] font-medium
                    transition-all"
                :class="
                    selected.includes(u.id)
                        ? 'border-lava/40 bg-lava/10 text-lava'
                        : 'border-border text-dim hover:text-white'
                "
                :title="isFriend(u.id) ? '' : 'Not your friend anymore: the share does not count'"
                @click="toggle(u.id)"
            >
                <Icon
                    :name="selected.includes(u.id) ? 'heroicons:check' : 'heroicons:user'"
                    size="11"
                />
                {{ u.username }}
                <Icon
                    v-if="!isFriend(u.id)"
                    name="heroicons:exclamation-triangle"
                    size="11"
                    class="text-amber-400"
                />
            </button>
        </div>
    </div>
</template>
