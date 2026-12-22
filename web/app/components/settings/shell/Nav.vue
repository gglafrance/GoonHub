<script setup lang="ts">
import type { SettingsSection } from '~/utils/settingsTabs';

// Sidebar of the settings (the whole screen on phones): the search, then every section. The
// results replace the sections while something is typed.
const props = defineProps<{ sections: SettingsSection[]; active?: string }>();
const emit = defineEmits<{ navigate: [] }>();

const query = ref('');
const cursor = ref(0);
const input = ref<HTMLInputElement | null>(null);
const list = ref<HTMLElement | null>(null);

const groups = computed(() =>
    (Object.keys(SETTINGS_GROUPS) as (keyof typeof SETTINGS_GROUPS)[])
        .map((id) => ({
            id,
            label: SETTINGS_GROUPS[id],
            sections: props.sections.filter((s) => s.group === id),
        }))
        .filter((g) => g.sections.length > 0),
);
const matches = computed(() => searchSettings(props.sections, query.value));
watch(query, () => (cursor.value = 0));

function move(step: number) {
    if (!matches.value.length) return;
    cursor.value = (cursor.value + step + matches.value.length) % matches.value.length;
    nextTick(() =>
        list.value?.querySelector('[data-cursor="true"]')?.scrollIntoView({ block: 'nearest' }),
    );
}
function leave() {
    query.value = '';
    emit('navigate');
}
async function open() {
    const match = matches.value[cursor.value];
    if (!match) return;
    await navigateTo(match.to);
    leave();
}
defineExpose({ focus: () => input.value?.focus() });
</script>

<template>
    <div class="flex min-h-0 flex-col gap-4">
        <div class="relative">
            <Icon
                name="heroicons:magnifying-glass"
                size="16"
                class="text-dim pointer-events-none absolute top-1/2 left-3 -translate-y-1/2"
            />
            <input
                ref="input"
                v-model="query"
                type="search"
                placeholder="Find a setting"
                aria-label="Find a setting"
                class="settings-input w-full pl-9 max-lg:h-11"
                @keydown.esc="query = ''"
                @keydown.down.prevent="move(1)"
                @keydown.up.prevent="move(-1)"
                @keydown.enter.prevent="open"
            />
        </div>

        <div v-if="query.trim()" ref="list" class="min-h-0 overflow-y-auto pb-6">
            <p v-if="!matches.length" class="text-dim px-3 py-2 text-[13px]">
                Nothing matches “{{ query.trim() }}”.
            </p>
            <NuxtLink
                v-for="(m, i) in matches"
                :key="m.to"
                :to="m.to"
                :data-cursor="i === cursor"
                class="block rounded-lg px-3 py-2"
                :class="i === cursor ? 'bg-white/8' : 'hover:bg-white/5'"
                @click="leave"
                @mousemove="cursor = i"
            >
                <span class="block text-sm text-white">{{ m.setting || m.page.label }}</span>
                <span class="text-dim block text-xs">
                    {{ m.section.label }}
                    <template v-if="m.setting && m.section.pages.length > 1">
                        › {{ m.page.label }}
                    </template>
                </span>
            </NuxtLink>
        </div>

        <nav
            v-else
            aria-label="Settings"
            class="min-h-0 space-y-5 overflow-y-auto pb-6 max-lg:space-y-7"
        >
            <section v-for="g in groups" :key="g.id">
                <h2 v-if="groups.length > 1" class="text-dim mb-1.5 px-3 text-xs font-medium">
                    {{ g.label }}
                </h2>
                <div
                    class="max-lg:settings-panel max-lg:divide-border max-lg:divide-y lg:space-y-px"
                >
                    <NuxtLink
                        v-for="s in g.sections"
                        :key="s.id"
                        :to="settingsPageLink(s.pages[0]!)"
                        :aria-current="s.id === active ? 'page' : undefined"
                        class="flex items-center gap-3 px-3 text-sm transition-colors max-lg:h-12
                            lg:h-8.5 lg:rounded-lg"
                        :class="
                            s.id === active
                                ? 'text-white/85 lg:bg-white/8 lg:font-medium lg:text-white'
                                : 'text-white/85 hover:bg-white/5 hover:text-white lg:text-white/75'
                        "
                        @click="leave"
                    >
                        <Icon
                            :name="s.icon"
                            size="17"
                            class="shrink-0"
                            :class="
                                s.id === active ? 'lg:text-lava text-white/45' : 'text-white/45'
                            "
                        />
                        <span class="flex-1 truncate">{{ s.label }}</span>
                        <span class="flex text-white/30 lg:hidden">
                            <Icon name="heroicons:chevron-right" size="15" />
                        </span>
                    </NuxtLink>
                </div>
            </section>
        </nav>
    </div>
</template>
