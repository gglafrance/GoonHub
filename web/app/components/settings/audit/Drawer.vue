<script setup lang="ts">
// Details drawer of an audit entry: who, what, the resource (link while it exists), the
// details and the request. Shortcuts to the history of the resource or of the user.
import type { AuditEntry } from '~/types/audit';

const props = defineProps<{
    entry: AuditEntry | null;
    canFilterActor: boolean;
}>();

const emit = defineEmits<{
    close: [];
    focusResource: [entry: AuditEntry];
    focusActor: [entry: AuditEntry];
}>();

const detailRows = computed(() =>
    Object.entries(props.entry?.details ?? {}).map(([key, value]) => ({
        key,
        text: auditDetailText(value),
    })),
);
const link = computed(() => (props.entry ? auditResourceLink(props.entry) : null));

const onKey = (e: KeyboardEvent) => {
    if (e.key === 'Escape' && props.entry) emit('close');
};
onMounted(() => window.addEventListener('keydown', onKey));
onBeforeUnmount(() => window.removeEventListener('keydown', onKey));

const rowClass = 'grid grid-cols-[7rem_1fr] gap-2 py-1.5 text-xs';
const keyClass = 'text-dim text-[11px]';
</script>

<template>
    <Teleport to="body">
        <Transition
            enter-active-class="transition-opacity duration-150"
            enter-from-class="opacity-0"
            leave-active-class="transition-opacity duration-150"
            leave-to-class="opacity-0"
        >
            <div
                v-if="entry"
                class="fixed inset-x-0 top-0 bottom-[var(--app-bottom-nav-h)] z-50 bg-black/50
                    backdrop-blur-sm"
                @click.self="emit('close')"
            >
                <aside
                    class="bg-panel/95 absolute inset-y-0 right-0 flex w-full max-w-lg flex-col
                        border-l border-white/10 shadow-2xl backdrop-blur-xl"
                    role="dialog"
                    aria-modal="true"
                    aria-label="Audit entry"
                >
                    <header
                        class="flex items-start justify-between gap-3 border-b border-white/8 p-4"
                    >
                        <div class="min-w-0">
                            <div class="flex items-center gap-2">
                                <span
                                    class="h-2 w-2 shrink-0 rounded-full"
                                    :class="auditSeverityClass(entry.severity)"
                                />
                                <h3 class="truncate text-sm font-semibold text-white">
                                    {{ entry.summary || entry.action_label || entry.action }}
                                </h3>
                            </div>
                            <p class="text-dim mt-1 text-[11px]">
                                <UiFormattedDate :datetime="entry.created_at" time />
                                ·
                                <NuxtTime :datetime="entry.created_at" relative />
                            </p>
                        </div>
                        <button
                            class="text-dim rounded p-1 transition-colors hover:bg-white/5
                                hover:text-white"
                            aria-label="Close"
                            @click="emit('close')"
                        >
                            <Icon name="heroicons:x-mark" size="18" />
                        </button>
                    </header>

                    <div class="flex-1 space-y-4 overflow-y-auto p-4">
                        <section class="divide-y divide-white/5">
                            <div :class="rowClass">
                                <span :class="keyClass">Result</span>
                                <span
                                    :class="
                                        entry.status === 'failure' ? 'text-lava' : 'text-emerald'
                                    "
                                >
                                    {{ entry.status === 'failure' ? 'Failed' : 'Succeeded' }}
                                    <span v-if="entry.http_status" class="text-dim">
                                        (HTTP {{ entry.http_status }})
                                    </span>
                                </span>
                            </div>
                            <div :class="rowClass">
                                <span :class="keyClass">Who</span>
                                <span class="flex flex-wrap items-center gap-2 text-white">
                                    {{ auditActorLabel(entry) }}
                                    <button
                                        v-if="canFilterActor && entry.actor_user_id"
                                        class="text-lava text-[11px] hover:underline"
                                        @click="emit('focusActor', entry)"
                                    >
                                        All their actions
                                    </button>
                                </span>
                            </div>
                            <div :class="rowClass">
                                <span :class="keyClass">Action</span>
                                <span class="text-white">
                                    {{ entry.action_label || entry.action }}
                                    <code class="text-dim ml-1 text-[10px]">{{
                                        entry.action
                                    }}</code>
                                </span>
                            </div>
                            <div :class="rowClass">
                                <span :class="keyClass">Severity</span>
                                <span class="text-white capitalize">{{ entry.severity }}</span>
                            </div>
                            <div v-if="auditResourceLabel(entry)" :class="rowClass">
                                <span :class="keyClass">Resource</span>
                                <span class="min-w-0 text-white">
                                    <NuxtLink
                                        v-if="link"
                                        :to="link"
                                        class="hover:text-lava break-words transition-colors"
                                    >
                                        {{ auditResourceLabel(entry) }}
                                    </NuxtLink>
                                    <span v-else class="break-words">
                                        {{ auditResourceLabel(entry) }}
                                    </span>
                                    <span
                                        v-if="entry.resource_current_label"
                                        class="text-dim block text-[11px]"
                                    >
                                        Now: {{ entry.resource_current_label }}
                                    </span>
                                    <span
                                        v-if="entry.resource_exists === false"
                                        class="text-dim block text-[11px]"
                                    >
                                        No longer exists
                                    </span>
                                    <button
                                        class="text-lava block text-[11px] hover:underline"
                                        @click="emit('focusResource', entry)"
                                    >
                                        History of this {{ entry.resource_type.replace(/_/g, ' ') }}
                                    </button>
                                </span>
                            </div>
                        </section>

                        <section v-if="detailRows.length">
                            <h4
                                class="text-dim mb-1 text-[10px] font-semibold tracking-wider
                                    uppercase"
                            >
                                Details
                            </h4>
                            <div class="divide-y divide-white/5">
                                <div v-for="row in detailRows" :key="row.key" :class="rowClass">
                                    <span :class="keyClass" class="break-all">{{ row.key }}</span>
                                    <span class="font-mono text-[11px] break-all text-white/90">
                                        {{ row.text }}
                                    </span>
                                </div>
                            </div>
                        </section>

                        <section>
                            <h4
                                class="text-dim mb-1 text-[10px] font-semibold tracking-wider
                                    uppercase"
                            >
                                Request
                            </h4>
                            <div class="divide-y divide-white/5">
                                <div v-if="entry.http_route" :class="rowClass">
                                    <span :class="keyClass">Route</span>
                                    <span class="font-mono text-[11px] break-all text-white/90">
                                        {{ entry.http_method }} {{ entry.http_route }}
                                    </span>
                                </div>
                                <div v-if="entry.ip" :class="rowClass">
                                    <span :class="keyClass">IP</span>
                                    <span class="font-mono text-[11px] text-white/90">
                                        {{ entry.ip }}
                                    </span>
                                </div>
                                <div v-if="entry.user_agent" :class="rowClass">
                                    <span :class="keyClass">User agent</span>
                                    <span class="text-[11px] break-words text-white/90">
                                        {{ entry.user_agent }}
                                    </span>
                                </div>
                                <div v-if="entry.request_id" :class="rowClass">
                                    <span :class="keyClass">Request ID</span>
                                    <span class="font-mono text-[11px] break-all text-white/90">
                                        {{ entry.request_id }}
                                    </span>
                                </div>
                                <div :class="rowClass">
                                    <span :class="keyClass">Entry</span>
                                    <span class="font-mono text-[11px] text-white/90">
                                        #{{ entry.id }} · {{ entry.category }}
                                    </span>
                                </div>
                            </div>
                        </section>
                    </div>
                </aside>
            </div>
        </Transition>
    </Teleport>
</template>
