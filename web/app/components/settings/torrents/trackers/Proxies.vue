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
    <div class="glass-panel space-y-3 p-5">
        <div class="flex items-start justify-between gap-3">
            <div>
                <h3 class="text-sm font-semibold text-white">Proxies</h3>
                <p class="text-dim mt-0.5 text-[11px]">
                    An account set to a proxy only connects through it: when the proxy fails, its
                    requests fail (no direct fallback). socks5h lets the proxy resolve the names, so
                    no DNS request leaves without it.
                </p>
            </div>
            <button
                type="button"
                class="border-lava/40 text-lava hover:bg-lava/10 shrink-0 rounded-md border px-3
                    py-1 text-xs"
                @click="openModal(null)"
            >
                Add a proxy
            </button>
        </div>
        <p v-if="proxies.length === 0" class="text-dim text-xs">
            No proxy: accounts connect directly.
        </p>
        <ul v-else class="divide-border/50 divide-y">
            <li v-for="p in proxies" :key="p.id" class="space-y-1 py-2">
                <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
                    <span class="text-xs font-medium text-white">{{ p.name }}</span>
                    <code class="text-muted text-[11px]"
                        >{{ p.scheme }}://{{ p.host }}:{{ p.port }}</code
                    >
                    <span v-if="p.username" class="text-dim text-[11px]">
                        user {{ p.username }}{{ p.has_password ? ' (password saved)' : '' }}
                    </span>
                    <span class="text-dim text-[11px]">
                        {{ p.used_by?.length ? `used by ${p.used_by.join(', ')}` : 'unused' }}
                    </span>
                    <span class="ml-auto flex gap-1.5">
                        <button
                            type="button"
                            class="border-border text-muted rounded-md border px-2 py-0.5
                                text-[11px] hover:text-white disabled:opacity-40"
                            :disabled="testing === p.id"
                            @click="test(p)"
                        >
                            {{ testing === p.id ? 'Testing...' : 'Test' }}
                        </button>
                        <button
                            type="button"
                            class="border-border text-muted rounded-md border px-2 py-0.5
                                text-[11px] hover:text-white"
                            @click="openModal(p)"
                        >
                            Edit
                        </button>
                        <button
                            type="button"
                            class="border-border text-dim hover:text-lava rounded-md border px-2
                                py-0.5 text-[11px]"
                            @click="deleting = p"
                        >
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
        <p v-if="error" class="text-lava text-[11px]">{{ error }}</p>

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
    </div>
</template>
