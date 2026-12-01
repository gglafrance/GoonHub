<script setup lang="ts">
// Seeding tab: the policy of the torrent's tracker, its seeding time and ratio against the
// policy, why the rotation keeps it seeding or stopped, pin / exclude / re-enable toggles
// (torrents:policies), share limits (torrents:manage) and its rotation log.
import type { TorrentDetail } from '~/types/torrents';
import type { TorrentSeedingUpdate, TorrentSeedingView } from '~/types/torrentSeeding';

const props = defineProps<{ torrent: TorrentDetail }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrentSeeding();
const perms = useMyPermissions();
const view = ref<TorrentSeedingView | null>(null);
const loading = ref(true);
const busy = ref(false);
const error = ref('');
const canEdit = computed(() => perms.has('torrents:policies'));

async function load() {
    try {
        view.value = await api.getTorrentSeeding(props.torrent.id);
        error.value = '';
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to load the seeding state';
    } finally {
        loading.value = false;
    }
}

async function update(body: TorrentSeedingUpdate) {
    busy.value = true;
    try {
        view.value = await api.updateTorrentSeeding(props.torrent.id, body);
        error.value = '';
        emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to update';
    } finally {
        busy.value = false;
    }
}

onMounted(load);

const decision = computed(() => view.value?.decision ?? null);
const actionText = computed(() => {
    const d = decision.value;
    if (!d || !view.value?.rotation_enabled) return '';
    if (d.action === 'start') return 'The next run starts it.';
    if (d.action === 'stop') return 'The next run stops it.';
    return '';
});
</script>

<template>
    <div class="space-y-4">
        <div v-if="loading" class="text-dim py-6 text-center text-xs">Loading...</div>
        <p
            v-if="error"
            class="border-lava/20 bg-lava/5 text-lava rounded-lg border px-3 py-2 text-xs"
        >
            {{ error }}
        </p>
        <template v-if="view">
            <section class="glass-panel space-y-3 p-4">
                <header class="flex flex-wrap items-start justify-between gap-2">
                    <div>
                        <h3 class="text-sm font-semibold text-white">Seeding policy</h3>
                        <p class="text-dim mt-0.5 text-[11px]">
                            {{ view.tracker_host || '(no tracker)' }} .
                            {{ view.policy.tracker_host ? 'its own policy' : 'default policy' }}
                            <template v-if="!view.policy.enabled"> (rotation off)</template>
                        </p>
                    </div>
                    <span
                        class="rounded-full px-2 py-0.5 text-[10px] font-medium"
                        :class="
                            view.rotation_enabled
                                ? 'bg-emerald/10 text-emerald'
                                : 'text-dim bg-white/5'
                        "
                    >
                        Rotation {{ view.rotation_enabled ? 'on' : 'off' }}
                    </span>
                </header>
                <TorrentsTabsSeedingProgress :view="view" />
            </section>

            <section class="glass-panel space-y-2 p-4">
                <h3 class="text-sm font-semibold text-white">Rotation</h3>
                <p v-if="!view.live" class="text-dim text-xs">The torrent is not in qBittorrent.</p>
                <template v-else-if="decision">
                    <p class="text-xs text-white">
                        <Icon
                            :name="decision.desired ? 'heroicons:play' : 'heroicons:pause'"
                            size="12"
                            :class="decision.desired ? 'text-emerald' : 'text-dim'"
                        />
                        {{ seedReasonLabel(decision.reason) }}
                    </p>
                    <p class="text-dim text-[11px]">
                        {{ decision.active ? 'Seeding now' : 'Not seeding' }}
                        <template v-if="decision.group">
                            . group {{ SEED_GROUPS[decision.group] ?? decision.group }}
                        </template>
                        <template v-if="decision.rank">
                            . rank {{ decision.rank }} on its tracker</template
                        >
                        <template v-if="view.managed"> . tagged {{ view.managed_tag }}</template>
                    </p>
                    <p v-if="actionText" class="text-lava text-[11px]">{{ actionText }}</p>
                </template>
                <p
                    v-if="view.tracker_message"
                    class="text-[11px]"
                    :class="view.unregistered ? 'text-lava' : 'text-dim'"
                >
                    Tracker: {{ view.tracker_message }}
                </p>
                <div v-if="canEdit" class="flex flex-wrap gap-2 pt-1">
                    <button
                        type="button"
                        class="rounded-md border px-3 py-1 text-[11px] disabled:opacity-40"
                        :class="
                            view.state.pinned
                                ? 'border-emerald/40 bg-emerald/10 text-emerald'
                                : 'border-border text-muted hover:text-white'
                        "
                        :disabled="busy"
                        title="Always seed this torrent (above the caps)"
                        @click="update({ pinned: !view.state.pinned })"
                    >
                        <Icon name="heroicons:bookmark" size="11" />
                        {{ view.state.pinned ? 'Pinned' : 'Pin (always seed)' }}
                    </button>
                    <button
                        type="button"
                        class="rounded-md border px-3 py-1 text-[11px] disabled:opacity-40"
                        :class="
                            view.state.excluded
                                ? 'border-lava/40 bg-lava/10 text-lava'
                                : 'border-border text-muted hover:text-white'
                        "
                        :disabled="busy"
                        title="The rotation never starts nor stops it"
                        @click="update({ excluded: !view.state.excluded })"
                    >
                        <Icon name="heroicons:no-symbol" size="11" />
                        {{ view.state.excluded ? 'Excluded' : 'Exclude from the rotation' }}
                    </button>
                    <button
                        v-if="view.state.override"
                        type="button"
                        class="border-lava/40 text-lava hover:bg-lava/10 rounded-md border px-3 py-1
                            text-[11px] disabled:opacity-40"
                        :disabled="busy"
                        @click="update({ re_enable: true })"
                    >
                        Let the rotation manage it again
                    </button>
                </div>
            </section>

            <TorrentsTabsSeedingShareLimits
                v-if="perms.has('torrents:manage') && view.live"
                :torrent-id="torrent.id"
                :limits="view.share_limits"
                @saved="load"
            />
            <TorrentsTabsSeedingLog :entries="view.log" />
        </template>
    </div>
</template>
