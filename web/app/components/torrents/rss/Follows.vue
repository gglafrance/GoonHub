<script setup lang="ts">
// Followed performers: their rule, the names it matches, sync state; follow another one
// (actor picker), edit, sync now, unfollow.
import type { TorrentRssFollow, TorrentRssOverview } from '~/types/torrentRss';

const props = defineProps<{ overview: TorrentRssOverview }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrentRss();
const picking = ref(false);
const target = ref<{ id: number; name: string; follow: TorrentRssFollow | null } | null>(null);
const removing = ref<TorrentRssFollow | null>(null);
const keepRule = ref(false);
const busy = ref(false);
const error = ref('');
function picked(id: number) {
    picking.value = false;
    const existing = props.overview.follows.find((f) => f.actor_id === id) ?? null;
    target.value = { id, name: existing?.actor_name ?? '', follow: existing };
}

async function syncNow() {
    busy.value = true;
    error.value = '';
    try {
        await api.syncFollows();
        emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The sync failed';
    } finally {
        busy.value = false;
    }
}

async function confirmRemove() {
    const f = removing.value;
    removing.value = null;
    if (!f) return;
    try {
        await api.unfollow(f.id, keepRule.value);
        emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to unfollow';
    }
}
</script>

<template>
    <div class="space-y-3">
        <div class="flex flex-wrap items-center justify-between gap-2">
            <p class="text-dim text-xs">
                Each followed performer has an auto-download rule built from the name and aliases,
                updated when they change.
            </p>
            <div class="flex gap-2">
                <button
                    type="button"
                    class="border-border text-muted rounded-md border px-3 py-1 text-xs
                        hover:text-white disabled:opacity-40"
                    :disabled="busy"
                    @click="syncNow"
                >
                    Rebuild the rules
                </button>
                <button
                    type="button"
                    class="bg-lava hover:bg-lava-glow rounded-md px-3 py-1 text-xs font-semibold
                        text-white"
                    @click="picking = true"
                >
                    Follow a performer
                </button>
            </div>
        </div>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
        <p
            v-if="overview.follows.length === 0"
            class="glass-panel text-dim p-6 text-center text-xs"
        >
            No followed performer yet. Use the button above or the RSS button of a performer's page.
        </p>
        <ul class="space-y-2">
            <li
                v-for="f in overview.follows"
                :key="f.id"
                class="glass-panel flex flex-wrap items-start gap-3 p-3"
            >
                <div class="min-w-0 flex-1">
                    <NuxtLink
                        v-if="f.actor_uuid"
                        :to="`/actors/${f.actor_uuid}`"
                        class="text-xs font-medium text-white hover:underline"
                    >
                        {{ f.actor_name }}
                    </NuxtLink>
                    <span v-else class="text-dim text-xs">Deleted actor #{{ f.actor_id }}</span>
                    <p class="text-dim text-[11px]">
                        Rule "{{ f.rule_name }}" . {{ f.synced_names.join(', ') || 'no name' }}
                    </p>
                    <p v-if="f.out_of_date" class="text-[11px] text-amber-400">
                        Names changed: {{ f.current_names.join(', ') }} (updated within 10 minutes)
                    </p>
                    <p v-if="f.sync_error" class="text-lava text-[11px]">{{ f.sync_error }}</p>
                </div>
                <div class="flex gap-2 text-[11px]">
                    <button
                        type="button"
                        class="text-dim hover:text-white"
                        @click="target = { id: f.actor_id, name: f.actor_name, follow: f }"
                    >
                        Edit
                    </button>
                    <button type="button" class="text-dim hover:text-lava" @click="removing = f">
                        Unfollow
                    </button>
                </div>
            </li>
        </ul>
        <ActorPickerModal
            :visible="picking"
            title="Follow a performer"
            @select="picked"
            @close="picking = false"
        />
        <TorrentsRssFollowModal
            v-if="target"
            :actor-id="target.id"
            :actor-name="target.name"
            :follow="target.follow"
            @close="target = null"
            @saved="
                target = null;
                emit('changed');
            "
        />
        <UiConfirmModal
            :visible="removing !== null"
            title="Unfollow this performer?"
            confirm-label="Unfollow"
            @close="removing = null"
            @confirm="confirmRemove"
        >
            <p>{{ removing?.actor_name }} is no longer followed.</p>
            <label class="flex items-center gap-2">
                <input v-model="keepRule" type="checkbox" class="accent-lava" />
                Keep the qBittorrent rule (no longer updated)
            </label>
        </UiConfirmModal>
    </div>
</template>
