<script setup lang="ts">
// Entries of the audit log: time, who, what, on which resource, result. A row opens the
// details drawer; the resource links to its page while it exists.
import type { AuditEntry } from '~/types/audit';

defineProps<{ entries: AuditEntry[] }>();
const emit = defineEmits<{ select: [entry: AuditEntry] }>();
</script>

<template>
    <div class="space-y-1">
        <div
            v-for="entry in entries"
            :key="entry.id"
            role="button"
            tabindex="0"
            class="group border-border/50 bg-surface/30 flex cursor-pointer flex-col gap-1
                rounded-lg border px-3 py-2 transition-colors hover:border-white/15
                focus-visible:border-white/25 focus-visible:outline-none sm:flex-row sm:items-center
                sm:gap-3"
            @click="emit('select', entry)"
            @keydown.enter="emit('select', entry)"
        >
            <div class="flex min-w-0 items-center gap-2 sm:w-40 sm:shrink-0">
                <span
                    class="h-1.5 w-1.5 shrink-0 rounded-full"
                    :class="auditSeverityClass(entry.severity)"
                    :title="entry.severity"
                />
                <UiFormattedDate
                    :datetime="entry.created_at"
                    time
                    class="text-dim truncate font-mono text-[11px]"
                />
            </div>
            <div class="min-w-0 truncate text-xs text-white/80 sm:w-32 sm:shrink-0">
                <Icon
                    v-if="entry.actor_kind === 'system'"
                    name="heroicons:cpu-chip"
                    size="12"
                    class="text-dim mr-1 align-[-2px]"
                />
                {{ auditActorLabel(entry) }}
            </div>
            <div class="min-w-0 flex-1">
                <div class="truncate text-xs text-white">
                    {{ entry.summary || entry.action_label || entry.action }}
                </div>
                <div v-if="auditResourceLabel(entry)" class="text-dim truncate text-[11px]">
                    <NuxtLink
                        v-if="auditResourceLink(entry)"
                        :to="auditResourceLink(entry)!"
                        class="hover:text-lava transition-colors"
                        @click.stop
                    >
                        {{ auditResourceLabel(entry) }}
                    </NuxtLink>
                    <span v-else>{{ auditResourceLabel(entry) }}</span>
                    <span v-if="entry.resource_exists === false" class="text-white/30">
                        (deleted)
                    </span>
                </div>
            </div>
            <div class="flex shrink-0 items-center gap-2">
                <span
                    v-if="entry.status === 'failure'"
                    class="border-lava/30 bg-lava/10 text-lava rounded-full border px-2 py-0.5
                        text-[10px] font-medium"
                >
                    Failed{{ entry.http_status ? ` ${entry.http_status}` : '' }}
                </span>
                <Icon
                    name="heroicons:chevron-right"
                    size="14"
                    class="text-dim hidden transition-colors group-hover:text-white sm:block"
                />
            </div>
        </div>
    </div>
</template>
