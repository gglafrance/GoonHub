<script setup lang="ts">
import type { PmvAdminSettings } from '~/types/pmv';

// Instance settings of the PMV generator (docs/PMV.md "Configuration", pmv:manage).
const { fetchAdminSettings, updateAdminSettings } = useApiPmv();
const pmv = usePmvStore();

type NumberKey = Exclude<keyof PmvAdminSettings, 'enabled'>;
const FIELDS: { key: NumberKey; label: string; hint: string; min: number; max: number }[] = [
    {
        key: 'max_track_mb',
        label: 'Largest music (MB)',
        hint: 'Size of the file a user sends. A smaller copy is kept.',
        min: 1,
        max: 2000,
    },
    {
        key: 'max_track_minutes',
        label: 'Longest music (minutes)',
        hint: 'A long music takes longer to analyse and needs more cuts.',
        min: 1,
        max: 60,
    },
    {
        key: 'max_storage_mb_per_user',
        label: 'Music storage per account (MB)',
        hint: '0 for no limit.',
        min: 0,
        max: 1_000_000,
    },
    {
        key: 'max_projects_per_user',
        label: 'PMVs per account',
        hint: '0 for no limit.',
        min: 0,
        max: 100_000,
    },
    {
        key: 'max_cuts_per_project',
        label: 'Cuts per PMV',
        hint: 'The generator cuts less often when a music would need more.',
        min: 10,
        max: 10_000,
    },
];

const settings = ref<PmvAdminSettings | null>(null);
const error = ref('');
const message = ref('');
const saving = ref(false);

onMounted(async () => {
    try {
        settings.value = await fetchAdminSettings();
    } catch (e) {
        error.value = (e as Error).message;
    }
});

const save = async () => {
    if (!settings.value) return;
    saving.value = true;
    error.value = '';
    message.value = '';
    try {
        settings.value = await updateAdminSettings(settings.value);
        message.value = 'Settings saved';
        void pmv.refresh();
    } catch (e) {
        error.value = (e as Error).message;
    } finally {
        saving.value = false;
    }
};
</script>

<template>
    <div class="space-y-6">
        <UiErrorAlert v-if="error" :message="error" />
        <div
            v-if="message"
            class="border-emerald/20 bg-emerald/5 text-emerald rounded-lg border px-3 py-2 text-xs"
        >
            {{ message }}
        </div>
        <LoadingSpinner v-if="!settings && !error" />
        <form v-else-if="settings" class="glass-panel space-y-5 p-5" @submit.prevent="save">
            <div class="flex items-center justify-between gap-4">
                <div>
                    <h3 class="text-sm font-semibold text-white">PMV generator</h3>
                    <p class="text-dim mt-0.5 text-xs">
                        Music videos cut on the beat, played in the browser from the videos of the
                        library. When off, the pages are hidden and nothing is deleted.
                    </p>
                </div>
                <UiToggle v-model="settings.enabled" />
            </div>
            <div class="grid gap-4 sm:grid-cols-2">
                <label v-for="f in FIELDS" :key="f.key" class="block space-y-1">
                    <span class="text-xs font-medium text-white">{{ f.label }}</span>
                    <input
                        v-model.number="settings[f.key]"
                        type="number"
                        required
                        :min="f.min"
                        :max="f.max"
                        class="border-border bg-void/80 focus:border-lava/40 focus:ring-lava/20
                            w-full rounded-lg border px-3.5 py-2.5 text-sm text-white focus:ring-1
                            focus:outline-none"
                    />
                    <span class="text-dim block text-[11px]">{{ f.hint }}</span>
                </label>
            </div>
            <p class="text-dim text-[11px]">
                Who may make, share and publish PMVs is set with the permissions of the roles.
            </p>
            <div class="flex justify-end">
                <button
                    type="submit"
                    class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-2 text-xs font-semibold
                        text-white transition-all disabled:opacity-50"
                    :disabled="saving"
                >
                    {{ saving ? 'Saving...' : 'Save' }}
                </button>
            </div>
        </form>
    </div>
</template>
