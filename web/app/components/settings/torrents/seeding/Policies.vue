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
    <SettingsSection
        title="Policies per tracker"
        description="Hit-and-run rule, target ratio, caps, priority order and exclusions. A tracker without its own policy uses the default one."
    >
        <template #actions>
            <button
                v-for="h in freeTrackers"
                :key="h"
                type="button"
                class="settings-button"
                @click="add(h)"
            >
                <Icon name="heroicons:plus" size="15" />
                {{ h }}
            </button>
            <button type="button" class="settings-button" @click="add()">
                <Icon name="heroicons:plus" size="15" />
                Other tracker
            </button>
        </template>
        <p v-if="error" class="text-lava px-4 py-3 text-[13px] sm:px-5">{{ error }}</p>
        <div
            v-for="p in policies"
            :key="p.id"
            class="flex flex-wrap items-center gap-3 px-4 py-3.5 sm:px-5"
        >
            <div class="min-w-0 flex-1 basis-52">
                <p class="text-sm font-medium text-white">
                    {{ p.tracker_host || 'Default policy' }}
                    <span v-if="!p.enabled" class="text-dim font-normal">(rotation off)</span>
                </p>
                <p class="text-dim mt-0.5 text-[13px]">
                    Minimum {{ formatMinutes(p.min_seeding_minutes) }} · ratio
                    {{ p.target_ratio || 'none' }}
                    <template v-if="p.max_seeding_minutes">
                        · stop after {{ formatMinutes(p.max_seeding_minutes) }}
                    </template>
                    <template v-if="p.max_active"> · at most {{ p.max_active }}</template>
                    <template v-if="p.idle_minutes">
                        · idle rotation {{ formatMinutes(p.idle_minutes) }}
                    </template>
                    · {{ p.priority_order.map(criterionLabel).join(', ') || 'no criteria' }}
                </p>
            </div>
            <div class="flex gap-2">
                <button type="button" class="settings-button" @click="edit(p)">Edit</button>
                <button
                    v-if="p.tracker_host"
                    type="button"
                    class="settings-button-danger"
                    @click="removing = p"
                >
                    Remove
                </button>
            </div>
        </div>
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
    </SettingsSection>
</template>
