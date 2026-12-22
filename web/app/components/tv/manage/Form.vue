<script setup lang="ts">
import type { TvEditorScope } from '~/composables/api/useApiTv';
import type { TvChannelBody, TvEditorChannel, TvEditorResponse, TvPreview } from '~/types/tv';

// Form of a TV channel: how it looks, who sees it, what it airs, its time slots, and the
// schedule it would have. Saving after a preview keeps the schedule that was previewed.
const props = defineProps<{
    scope: TvEditorScope;
    /** null: a new one */
    channel: TvEditorChannel | null;
    info: TvEditorResponse;
}>();

const emit = defineEmits<{
    saved: [channel: TvEditorChannel];
    /** Changed at once, without the form (its logo) */
    changed: [channel: TvEditorChannel];
    close: [];
}>();

const api = useApiTv().editor(props.scope);

type Draft = Required<Omit<TvChannelBody, 'seed' | 'number'>> & { number: number | '' };
const copy = <T,>(value: T): T => JSON.parse(JSON.stringify(value)) as T;
const c = props.channel;
const draft = ref<Draft>({
    name: c?.name ?? '',
    number: c?.number ?? '',
    description: c?.description ?? '',
    icon: c?.icon ?? 'heroicons:tv',
    color: c?.color ?? '',
    enabled: c?.enabled ?? true,
    chat_enabled: c?.chat_enabled ?? true,
    reactions_enabled: c?.reactions_enabled ?? true,
    audience: c?.audience ?? 'everyone',
    roles: [...(c?.roles ?? [])],
    rules: copy(c?.rules ?? { filters: {}, order: 'random' }),
    slots: copy(c?.slots ?? []),
    options: copy(c?.options ?? {}),
});

const body = (): TvChannelBody => {
    const { number, ...rest } = draft.value;
    return number === '' ? rest : { ...rest, number };
};

const error = ref('');
const saving = ref(false);

// Preview: of what is on screen, dropped as soon as the programmes would change
const preview = shallowRef<TvPreview | null>(null);
const previewing = ref(false);
const previewed = ref('');
const content = () => JSON.stringify([draft.value.rules, draft.value.slots, draft.value.options]);
const stale = computed(() => preview.value !== null && previewed.value !== content());

const runPreview = async () => {
    previewing.value = true;
    error.value = '';
    const of = content();
    try {
        const { rules, slots, options } = draft.value;
        preview.value = await api.preview(c?.id ?? null, { rules, slots, options });
        previewed.value = of;
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The schedule could not be previewed';
    } finally {
        previewing.value = false;
    }
};

const save = async () => {
    if (saving.value) return;
    if (!draft.value.name.trim()) {
        error.value = 'The channel needs a name';
        return;
    }
    saving.value = true;
    error.value = '';
    const seed = preview.value && !stale.value ? preview.value.seed : undefined;
    try {
        const sent = { ...body(), seed };
        emit('saved', c ? await api.update(c.id, sent) : await api.create(sent));
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'The channel could not be saved';
    } finally {
        saving.value = false;
    }
};
</script>

<template>
    <form class="space-y-4" @submit.prevent="save">
        <div class="flex items-center gap-2">
            <button
                type="button"
                class="text-dim hover:text-white"
                title="Back to the channels"
                aria-label="Back to the channels"
                @click="emit('close')"
            >
                <Icon name="heroicons:arrow-left" size="18" />
            </button>
            <h3 class="text-sm font-semibold text-white">
                {{ channel ? channel.name : 'New channel' }}
            </h3>
        </div>

        <TvManageLook
            v-model="draft"
            :scope="scope"
            :channel="channel"
            :roles="info.roles"
            @changed="emit('changed', $event)"
        />

        <section class="glass-panel space-y-3 p-4">
            <div>
                <h4 class="text-xs font-semibold text-white">What it airs</h4>
                <p class="text-dim text-[11px]">
                    {{
                        draft.slots.length
                            ? 'Outside the time slots below.'
                            : 'All day, unless there are time slots below.'
                    }}
                </p>
            </div>
            <TvManageRules v-model="draft.rules" />
            <TvManageOptions v-model="draft.options" :defaults="info.defaults" />
        </section>

        <TvManageSlots v-model="draft.slots" :time-zone="info.defaults.time_zone" />

        <section class="glass-panel space-y-2 p-4">
            <div>
                <h4 class="text-xs font-semibold text-white">While watching</h4>
                <p class="text-dim text-[11px]">Only while the settings of the TV allow them.</p>
            </div>
            <label class="flex items-center gap-2 text-xs text-white">
                <input v-model="draft.chat_enabled" type="checkbox" class="accent-lava" />
                Live chat
            </label>
            <label class="flex items-center gap-2 text-xs text-white">
                <input v-model="draft.reactions_enabled" type="checkbox" class="accent-lava" />
                Live reactions over the video
            </label>
        </section>

        <TvManagePreview
            :preview="preview"
            :stale="stale"
            :loading="previewing"
            :slots="draft.slots"
            @run="runPreview"
        />

        <ErrorAlert v-if="error" :message="error" />
        <div
            class="border-border bg-void/90 sticky bottom-[var(--app-bottom-nav-h,0px)] z-10 flex
                justify-end gap-2 border-t py-3"
        >
            <button
                type="button"
                class="text-dim px-3 text-xs hover:text-white"
                @click="emit('close')"
            >
                Cancel
            </button>
            <button
                type="submit"
                class="bg-lava hover:bg-lava-glow text-on-lava rounded-lg px-4 py-1.5 text-xs
                    font-semibold disabled:opacity-40"
                :disabled="saving"
            >
                {{ saving ? 'Saving...' : channel ? 'Save' : 'Create the channel' }}
            </button>
        </div>
    </form>
</template>
