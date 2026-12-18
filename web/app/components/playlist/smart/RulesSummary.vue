<script setup lang="ts">
import type { PlaylistDetail } from '~/types/playlist';

// The rules of a smart playlist on its page: what it picks, for whom, and the owner's actions
// (edit the rules, reshuffle a random order).
const props = defineProps<{ playlist: PlaylistDetail; isOwner: boolean }>();
const emit = defineEmits<{ reshuffled: [] }>();

const perms = useMyPermissions();
const api = useApiPlaylists();

const smart = computed(() => props.playlist.smart);
const lines = computed(() => (smart.value ? describeSmartRules(smart.value.filters) : []));
const personal = computed(() => (smart.value ? smartRulesArePersonal(smart.value.filters) : false));
const canEdit = computed(() => props.isOwner && perms.has('playlists:smart_create'));
const isRandom = computed(() => smart.value?.filters.sort === 'random');

const busy = ref(false);
const error = ref('');
const reshuffle = async () => {
    if (!smart.value || busy.value) return;
    busy.value = true;
    error.value = '';
    try {
        await api.updateSmartRules(
            props.playlist.uuid,
            { filters: smart.value.filters, limit: smart.value.limit ?? undefined },
            true,
        );
        emit('reshuffled');
    } catch (e: unknown) {
        error.value = e instanceof Error ? e.message : 'Failed to reshuffle';
    } finally {
        busy.value = false;
    }
};
</script>

<template>
    <div v-if="smart" class="glass-panel border-border mb-6 border p-4">
        <div class="mb-2 flex flex-wrap items-center gap-2">
            <Icon name="heroicons:sparkles" size="14" class="text-lava" />
            <span class="text-xs font-semibold text-white">Smart playlist</span>
            <span class="text-dim text-[11px]">
                {{ smart.total_matches }} match{{ smart.total_matches === 1 ? '' : 'es' }}, up to
                {{ smart.limit ?? smart.max_items }} listed
            </span>
            <div class="ml-auto flex gap-2">
                <button
                    v-if="canEdit && isRandom"
                    :disabled="busy"
                    class="border-border text-dim flex items-center gap-1 rounded-md border px-2.5
                        py-1 text-[11px] transition-colors hover:text-white disabled:opacity-40"
                    title="Draw a new random order"
                    @click="reshuffle"
                >
                    <Icon name="heroicons:arrow-path" size="12" />
                    Reshuffle
                </button>
                <NuxtLink
                    v-if="canEdit"
                    :to="`/playlists/smart/${playlist.uuid}`"
                    class="border-border text-dim flex items-center gap-1 rounded-md border px-2.5
                        py-1 text-[11px] transition-colors hover:text-white"
                >
                    <Icon name="heroicons:adjustments-horizontal" size="12" />
                    Edit rules
                </NuxtLink>
            </div>
        </div>
        <div class="flex flex-wrap gap-1.5">
            <span
                v-for="line in lines"
                :key="line"
                class="rounded-md bg-white/5 px-2 py-0.5 text-[11px] text-white/80"
            >
                {{ line }}
            </span>
            <span v-if="lines.length === 0" class="text-dim text-[11px]">Every video</span>
        </div>
        <p v-if="personal" class="text-dim mt-2 text-[11px]">
            <Icon name="heroicons:user" size="11" class="mr-0.5 align-[-1px]" />
            Personal rules: watched, rated, liked, O and marker rules use your own data, so each
            viewer gets their own list.
        </p>
        <p v-if="smart.unavailable" class="mt-2 text-[11px] text-amber-400">
            {{ smartUnavailableMessage(smart.unavailable) }}
        </p>
        <ErrorAlert v-if="error" :message="error" class="mt-2" />
    </div>
</template>
