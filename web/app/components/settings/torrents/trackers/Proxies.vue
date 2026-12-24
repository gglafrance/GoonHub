<script setup lang="ts">
// Proxies the tracker accounts can go through (never a silent fallback to a direct connection):
// list, add, edit, test, delete (refused while an account uses it).
import type { TrackerProxyTestResult, TrackerProxyView } from '~/types/trackerIndex';

defineProps<{ proxies: TrackerProxyView[] }>();
const emit = defineEmits<{ changed: [] }>();

const api = useApiTrackerIndex();
const editing = ref<TrackerProxyView | null>(null);
const modalOpen = ref(false);
const deleting = ref<TrackerProxyView | null>(null);
const error = ref('');
const testing = ref<number | null>(null);
const results = ref<Record<number, TrackerProxyTestResult>>({});

function openModal(p: TrackerProxyView | null) {
    editing.value = p;
    modalOpen.value = true;
}

async function test(p: TrackerProxyView) {
    testing.value = p.id;
    error.value = '';
    try {
        const res = await api.testProxy({ id: p.id });
        results.value = { ...results.value, [p.id]: res };
    } catch (e) {
        results.value = {
            ...results.value,
            [p.id]: { ok: false, error: e instanceof Error ? e.message : 'Failed', latency_ms: 0 },
        };
    } finally {
        testing.value = null;
    }
}

async function remove() {
    const p = deleting.value;
    deleting.value = null;
    if (!p) return;
    error.value = '';
    try {
        await api.deleteProxy(p.id);
        emit('changed');
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to delete the proxy';
    }
}
</script>

<template>
    <SettingsSection
        title="Proxies"
        description="An account set to a proxy only connects through it, never directly when it fails. With socks5h the proxy also resolves the names, so no DNS request leaves without it."
    >
        <template #actions>
            <button type="button" class="settings-button" @click="openModal(null)">
                <Icon name="heroicons:plus" size="15" />
                Add a proxy
            </button>
        </template>
        <p v-if="proxies.length === 0" class="text-dim px-5 py-6 text-center text-[13px]">
            No proxy: accounts connect directly.
        </p>
        <ul v-else class="divide-border divide-y">
            <li v-for="p in proxies" :key="p.id" class="space-y-1 px-4 py-3 sm:px-5">
                <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <span class="text-sm font-medium text-white">{{ p.name }}</span>
                    <code class="text-muted text-[13px]"
                        >{{ p.scheme }}://{{ p.host }}:{{ p.port }}</code
                    >
                    <span v-if="p.username" class="text-dim text-[13px]">
                        user {{ p.username }}{{ p.has_password ? ' (password saved)' : '' }}
                    </span>
                    <span class="text-dim text-[13px]">
                        {{ p.used_by?.length ? `used by ${p.used_by.join(', ')}` : 'unused' }}
                    </span>
                    <span class="flex gap-2 sm:ml-auto">
                        <button
                            type="button"
                            class="settings-button"
                            :disabled="testing === p.id"
                            @click="test(p)"
                        >
                            {{ testing === p.id ? 'Testing...' : 'Test' }}
                        </button>
                        <button type="button" class="settings-button" @click="openModal(p)">
                            Edit
                        </button>
                        <button type="button" class="settings-button" @click="deleting = p">
                            Delete
                        </button>
                    </span>
                </div>
                <SettingsTorrentsTrackersProxyTestResult
                    v-if="results[p.id]"
                    :result="results[p.id]!"
                />
            </li>
        </ul>
        <p v-if="error" class="text-lava px-4 py-3 text-[13px] sm:px-5">{{ error }}</p>

        <SettingsTorrentsTrackersProxyModal
            :visible="modalOpen"
            :proxy="editing"
            @close="modalOpen = false"
            @saved="
                modalOpen = false;
                emit('changed');
            "
        />
        <UiConfirmModal
            :visible="!!deleting"
            :title="`Delete the proxy ${deleting?.name ?? ''}?`"
            confirm-label="Delete"
            icon="heroicons:trash"
            @close="deleting = null"
            @confirm="remove"
        >
            <p>Only the proxy settings are deleted. A proxy an account uses cannot be deleted.</p>
        </UiConfirmModal>
    </SettingsSection>
</template>
