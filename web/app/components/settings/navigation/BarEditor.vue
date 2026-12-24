<script setup lang="ts">
import type { NavBarId } from '~/types/navLayout';

// The three zones of one bar in the editor, each a drop area.
const props = defineProps<{ bar: NavBarId }>();
const editor = useNavLayoutEditorContext();

const zones = computed(() =>
    NAV_ZONES.map((zone) => ({
        zone,
        label: NAV_ZONE_LABELS[zone],
        loc: { kind: 'zone' as const, bar: props.bar, zone },
        entries: editor.draft.value.bars[props.bar][zone],
    })),
);
</script>

<template>
    <section class="p-4 sm:px-5">
        <h4 class="mb-2 text-[13px] font-medium text-white">
            {{ NAV_BAR_LABELS[bar] }}
        </h4>
        <div class="grid grid-cols-1 gap-2 sm:grid-cols-3">
            <div v-for="z in zones" :key="z.zone" class="min-w-0">
                <div class="text-dim mb-1 text-xs">{{ z.label }}</div>
                <SettingsNavigationEntryList
                    :loc="z.loc"
                    :entries="z.entries"
                    :label="`${NAV_BAR_LABELS[bar]}, ${z.label}`"
                />
            </div>
        </div>
    </section>
</template>
