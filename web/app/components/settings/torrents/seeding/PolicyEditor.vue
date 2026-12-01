<script setup lang="ts">
// Editor of one seeding policy (modal). Times are entered in hours, stored in minutes.
import type { SeedCriterion, TorrentSeedingPolicyInput } from '~/types/torrentSeeding';

const props = defineProps<{
    policyId: number | null;
    initial: TorrentSeedingPolicyInput;
    criteria: SeedCriterion[];
    trackers: string[];
}>();
const emit = defineEmits<{ close: []; saved: [] }>();

const api = useApiTorrentSeeding();
const isDefault = computed(() => props.policyId !== null && props.initial.tracker_host === '');
const form = ref({ ...props.initial, priority_order: [...props.initial.priority_order] });
const hours = (m: number | null) => (m == null ? null : Math.round((m / 60) * 100) / 100);
const minHours = ref(hours(form.value.min_seeding_minutes) ?? 0);
const maxHours = ref<number | null>(hours(form.value.max_seeding_minutes));
const idleHours = ref(hours(form.value.idle_minutes) ?? 0);
const cooldownHours = ref(hours(form.value.cooldown_minutes) ?? 0);
const categories = ref(form.value.exclude_categories.join(', '));
const tags = ref(form.value.exclude_tags.join(', '));
const addCriterion = ref('');
const saving = ref(false);
const error = ref('');

const unused = computed(() =>
    props.criteria.filter((c) => !form.value.priority_order.includes(c.id)),
);
const labelOf = (id: string) => props.criteria.find((c) => c.id === id)?.label ?? id;

function pushCriterion() {
    if (!addCriterion.value) return;
    form.value.priority_order = [...form.value.priority_order, addCriterion.value];
    addCriterion.value = '';
}

async function save() {
    saving.value = true;
    error.value = '';
    const body: TorrentSeedingPolicyInput = {
        ...form.value,
        min_seeding_minutes: Math.round(Number(minHours.value) * 60),
        max_seeding_minutes:
            maxHours.value === null || String(maxHours.value) === ''
                ? null
                : Math.round(Number(maxHours.value) * 60),
        idle_minutes: Math.round(Number(idleHours.value) * 60),
        cooldown_minutes: Math.round(Number(cooldownHours.value) * 60),
        exclude_categories: splitSeedingList(categories.value),
        exclude_tags: splitSeedingList(tags.value),
    };
    try {
        if (props.policyId === null) await api.createPolicy(body);
        else await api.updatePolicy(props.policyId, body);
        emit('saved');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the policy';
    } finally {
        saving.value = false;
    }
}

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <Teleport to="body">
        <div
            class="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/70
                p-2 backdrop-blur-sm sm:p-6"
            @click.self="emit('close')"
        >
            <div class="glass-panel border-border w-full max-w-2xl space-y-4 border p-5">
                <div class="flex items-center justify-between">
                    <h3 class="text-sm font-semibold text-white">
                        {{ isDefault ? 'Default policy' : policyId ? 'Edit policy' : 'New policy' }}
                    </h3>
                    <button type="button" class="text-dim hover:text-white" @click="emit('close')">
                        <Icon name="heroicons:x-mark" size="18" />
                    </button>
                </div>
                <div class="grid gap-3 sm:grid-cols-2">
                    <label v-if="!isDefault" class="text-dim text-[11px] sm:col-span-2">
                        Tracker host (or an announce URL)
                        <input v-model="form.tracker_host" list="seed-trackers" :class="input" />
                        <datalist id="seed-trackers">
                            <option v-for="h in trackers" :key="h" :value="h" />
                        </datalist>
                    </label>
                    <div class="flex items-center justify-between gap-3 sm:col-span-2">
                        <span class="text-dim text-[11px]">
                            Rotation on for this tracker (off: its torrents are never started nor
                            stopped)
                        </span>
                        <UiToggle v-model="form.enabled" />
                    </div>
                    <label class="text-dim text-[11px]">
                        Minimum seeding time (hours, hit-and-run)
                        <input
                            v-model.number="minHours"
                            type="number"
                            min="0"
                            step="1"
                            :class="input"
                        />
                    </label>
                    <label class="text-dim text-[11px]">
                        Target ratio (0: none)
                        <input
                            v-model.number="form.target_ratio"
                            type="number"
                            min="0"
                            step="0.1"
                            :class="input"
                        />
                    </label>
                    <label class="text-dim text-[11px]">
                        Stop after (hours, once the targets are met; empty: never)
                        <input
                            v-model.number="maxHours"
                            type="number"
                            min="0"
                            step="1"
                            :class="input"
                        />
                    </label>
                    <label class="text-dim text-[11px]">
                        Seeding at most on this tracker (0: global cap only)
                        <input
                            v-model.number="form.max_active"
                            type="number"
                            min="0"
                            :class="input"
                        />
                    </label>
                    <label class="text-dim text-[11px]">
                        Rotate out after no upload for (hours, 0: never)
                        <input
                            v-model.number="idleHours"
                            type="number"
                            min="0"
                            step="1"
                            :class="input"
                        />
                    </label>
                    <label class="text-dim text-[11px]">
                        Cooldown before starting a rotated-out torrent again (hours)
                        <input
                            v-model.number="cooldownHours"
                            type="number"
                            min="0"
                            step="1"
                            :class="input"
                        />
                    </label>
                    <div class="flex items-center justify-between gap-3 sm:col-span-2">
                        <span class="text-dim text-[11px]">
                            Keep seeding torrents that met their targets when slots are free
                        </span>
                        <UiToggle v-model="form.seed_satisfied" />
                    </div>
                </div>
                <div>
                    <p class="text-dim mb-1 text-[11px]">
                        Priority inside a group (below the minimum seeding time, then below the
                        target ratio, then the others)
                    </p>
                    <ol class="space-y-1">
                        <li
                            v-for="(c, i) in form.priority_order"
                            :key="c"
                            class="border-border flex items-center gap-2 rounded-md border px-2 py-1
                                text-xs text-white"
                        >
                            <span class="text-dim w-4 tabular-nums">{{ i + 1 }}</span>
                            <span class="flex-1">{{ labelOf(c) }}</span>
                            <button
                                type="button"
                                class="text-dim hover:text-white"
                                :disabled="i === 0"
                                @click="
                                    form.priority_order = moveItem(form.priority_order, i, i - 1)
                                "
                            >
                                <Icon name="heroicons:chevron-up" size="12" />
                            </button>
                            <button
                                type="button"
                                class="text-dim hover:text-white"
                                :disabled="i === form.priority_order.length - 1"
                                @click="
                                    form.priority_order = moveItem(form.priority_order, i, i + 1)
                                "
                            >
                                <Icon name="heroicons:chevron-down" size="12" />
                            </button>
                            <button
                                type="button"
                                class="text-dim hover:text-lava"
                                @click="
                                    form.priority_order = form.priority_order.filter((x) => x !== c)
                                "
                            >
                                <Icon name="heroicons:x-mark" size="12" />
                            </button>
                        </li>
                    </ol>
                    <div v-if="unused.length" class="mt-1.5 flex gap-1.5">
                        <select v-model="addCriterion" :class="input">
                            <option value="">Add a criterion...</option>
                            <option v-for="c in unused" :key="c.id" :value="c.id">
                                {{ c.label }}
                            </option>
                        </select>
                        <button
                            type="button"
                            class="border-border text-muted rounded-md border px-3 text-xs
                                hover:text-white"
                            @click="pushCriterion"
                        >
                            Add
                        </button>
                    </div>
                </div>
                <div class="grid gap-3 sm:grid-cols-2">
                    <label class="text-dim text-[11px]">
                        Excluded categories (comma separated)
                        <input v-model="categories" :class="input" />
                    </label>
                    <label class="text-dim text-[11px]">
                        Excluded tags (comma separated)
                        <input v-model="tags" :class="input" />
                    </label>
                </div>
                <p v-if="error" class="text-lava text-xs">{{ error }}</p>
                <div class="flex justify-end gap-2">
                    <button
                        type="button"
                        class="border-border rounded-lg border px-3 py-1.5 text-xs text-white"
                        @click="emit('close')"
                    >
                        Cancel
                    </button>
                    <button
                        type="button"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                            font-semibold text-white disabled:opacity-40"
                        :disabled="saving"
                        @click="save"
                    >
                        {{ saving ? 'Saving...' : 'Save' }}
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
