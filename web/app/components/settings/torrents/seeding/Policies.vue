<script setup lang="ts">
// Seeding policies per tracker host (the default one applies to the trackers without their
// own): list, editor, removal.
import type {
    TorrentSeedingPolicy,
    TorrentSeedingPolicyInput,
    TorrentSeedingSettingsView,
} from '~/types/torrentSeeding';

const props = defineProps<{ view: TorrentSeedingSettingsView }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTorrentSeeding();
const editing = ref<{ id: number | null; input: TorrentSeedingPolicyInput } | null>(null);
const removing = ref<TorrentSeedingPolicy | null>(null);
const error = ref('');

const policies = computed(() =>
    [...props.view.policies].sort((a, b) =>
        a.tracker_host === ''
            ? -1
            : b.tracker_host === ''
              ? 1
              : a.tracker_host.localeCompare(b.tracker_host),
    ),
);
const defaultPolicy = computed(() => props.view.policies.find((p) => p.tracker_host === ''));
const freeTrackers = computed(() =>
    props.view.trackers.filter((h) => !props.view.policies.some((p) => p.tracker_host === h)),
);
const criterionLabel = (id: string) => props.view.criteria.find((c) => c.id === id)?.label ?? id;

function edit(p: TorrentSeedingPolicy) {
    const { id, ...input } = p;
    editing.value = { id, input: { ...input, priority_order: [...input.priority_order] } };
}

function add(host = '') {
    editing.value = { id: null, input: newPolicyFrom(defaultPolicy.value, host) };
}

async function confirmRemove() {
    const p = removing.value;
    removing.value = null;
    if (!p) return;
    try {
        await api.deletePolicy(p.id);
        emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to remove the policy';
    }
}
</script>

<template>
    <div class="glass-panel space-y-3 p-5">
        <div class="flex flex-wrap items-start justify-between gap-2">
            <div>
                <h3 class="text-sm font-semibold text-white">Policies per tracker</h3>
                <p class="text-dim mt-0.5 text-[11px]">
                    Hit-and-run rule (minimum seeding time), target ratio, caps, priority order and
                    exclusions. Trackers without their own policy use the default one.
                </p>
            </div>
            <div class="flex flex-wrap gap-1.5">
                <button
                    v-for="h in freeTrackers"
                    :key="h"
                    type="button"
                    class="border-border text-muted hover:border-lava/30 rounded-md border px-2 py-1
                        text-[11px] hover:text-white"
                    @click="add(h)"
                >
                    + {{ h }}
                </button>
                <button
                    type="button"
                    class="border-border text-muted hover:border-lava/30 rounded-md border px-2 py-1
                        text-[11px] hover:text-white"
                    @click="add()"
                >
                    + Other tracker
                </button>
            </div>
        </div>
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>
        <ul class="divide-border/50 divide-y">
            <li v-for="p in policies" :key="p.id" class="flex flex-wrap items-center gap-3 py-2">
                <div class="min-w-0 flex-1">
                    <p class="text-xs font-medium text-white">
                        {{ p.tracker_host || 'Default policy' }}
                        <span v-if="!p.enabled" class="text-dim font-normal">(rotation off)</span>
                    </p>
                    <p class="text-dim text-[11px]">
                        minimum {{ formatMinutes(p.min_seeding_minutes) }} . ratio
                        {{ p.target_ratio || 'none' }}
                        <template v-if="p.max_seeding_minutes">
                            . stop after {{ formatMinutes(p.max_seeding_minutes) }}
                        </template>
                        <template v-if="p.max_active"> . at most {{ p.max_active }}</template>
                        <template v-if="p.idle_minutes">
                            . idle rotation {{ formatMinutes(p.idle_minutes) }}
                        </template>
                        . {{ p.priority_order.map(criterionLabel).join(', ') || 'no criteria' }}
                    </p>
                </div>
                <button
                    type="button"
                    class="text-dim text-[11px] hover:text-white"
                    @click="edit(p)"
                >
                    Edit
                </button>
                <button
                    v-if="p.tracker_host"
                    type="button"
                    class="text-dim hover:text-lava text-[11px]"
                    @click="removing = p"
                >
                    Remove
                </button>
            </li>
        </ul>
        <SettingsTorrentsSeedingPolicyEditor
            v-if="editing"
            :policy-id="editing.id"
            :initial="editing.input"
            :criteria="view.criteria"
            :trackers="freeTrackers"
            @close="editing = null"
            @saved="
                editing = null;
                emit('changed');
            "
        />
        <UiConfirmModal
            :visible="removing !== null"
            title="Remove this policy?"
            confirm-label="Remove"
            @close="removing = null"
            @confirm="confirmRemove"
        >
            <p>{{ removing?.tracker_host }} will use the default policy.</p>
        </UiConfirmModal>
    </div>
</template>
