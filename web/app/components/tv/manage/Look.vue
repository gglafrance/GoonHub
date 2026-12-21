<script setup lang="ts">
import type { TvEditorScope } from '~/composables/api/useApiTv';
import type { TvAudience, TvEditorChannel } from '~/types/tv';

// How a TV channel looks and who sees it. The logo is saved at once (an existing channel only).
interface Look {
    name: string;
    number: number | '';
    description: string;
    icon: string;
    color: string;
    audience: TvAudience;
    roles: string[];
}
const draft = defineModel<Look>({ required: true });

const props = defineProps<{
    scope: TvEditorScope;
    channel: TvEditorChannel | null;
    roles: string[];
}>();
const emit = defineEmits<{ changed: [channel: TvEditorChannel] }>();

const api = useApiTv().editor(props.scope);
const logo = ref<TvEditorChannel | null>(props.channel);
const logoError = ref('');
const logoBusy = ref(false);
const fileEl = ref<HTMLInputElement | null>(null);

const setLogo = async (action: () => Promise<TvEditorChannel>) => {
    logoBusy.value = true;
    logoError.value = '';
    try {
        logo.value = await action();
        emit('changed', logo.value);
    } catch (e) {
        logoError.value = e instanceof Error ? e.message : 'The logo could not be saved';
    } finally {
        logoBusy.value = false;
    }
};
const onFile = (e: Event) => {
    const field = e.target as HTMLInputElement;
    const file = field.files?.[0];
    field.value = '';
    const id = props.channel?.id;
    if (file && id) void setLogo(() => api.setLogo(id, file));
};
const removeLogo = () => {
    const id = props.channel?.id;
    if (id) void setLogo(() => api.deleteLogo(id));
};
const setColor = (e: Event) => {
    draft.value.color = (e.target as HTMLInputElement).value;
};

const input =
    'border-border bg-void/80 focus:border-lava/40 w-full rounded-lg border px-3 py-2 text-sm text-white placeholder-white/30 outline-none';
const label = 'text-dim mb-1 block text-[11px] font-medium';
</script>

<template>
    <section class="glass-panel space-y-4 p-4">
        <div class="grid gap-3 sm:grid-cols-[1fr_6rem]">
            <label>
                <span :class="label">Name</span>
                <input v-model="draft.name" maxlength="60" required :class="input" />
            </label>
            <label>
                <span :class="label">Number</span>
                <input
                    v-model.number="draft.number"
                    type="number"
                    min="1"
                    max="9999"
                    placeholder="Auto"
                    :class="input"
                />
            </label>
        </div>
        <label class="block">
            <span :class="label">Description</span>
            <input
                v-model="draft.description"
                maxlength="500"
                placeholder="Optional"
                :class="input"
            />
        </label>

        <div>
            <span :class="label">Icon and colour</span>
            <div class="flex flex-wrap items-center gap-1.5">
                <button
                    v-for="i in TV_CHANNEL_ICONS"
                    :key="i"
                    type="button"
                    class="flex h-8 w-8 items-center justify-center rounded-lg border
                        transition-colors"
                    :class="[
                        draft.icon === i
                            ? 'border-lava bg-white/10'
                            : 'hover:border-border border-transparent',
                        draft.color ? '' : 'text-lava',
                    ]"
                    :style="{ color: draft.color || undefined }"
                    :aria-label="i.replace('heroicons:', '').replaceAll('-', ' ')"
                    :aria-pressed="draft.icon === i"
                    @click="draft.icon = i"
                >
                    <Icon :name="i" size="17" />
                </button>
                <input
                    type="color"
                    class="border-border ml-2 h-8 w-10 cursor-pointer rounded-lg border
                        bg-transparent p-0.5"
                    aria-label="Colour"
                    :value="draft.color"
                    @input="setColor"
                />
                <button
                    v-if="draft.color"
                    type="button"
                    class="text-dim text-[11px] hover:text-white"
                    @click="draft.color = ''"
                >
                    Use the theme colour
                </button>
            </div>
        </div>

        <div>
            <span :class="label">Logo</span>
            <div v-if="logo" class="flex items-center gap-3">
                <TvChannelLogo
                    :channel="{ ...logo, icon: draft.icon, color: draft.color }"
                    :size="48"
                />
                <input
                    ref="fileEl"
                    type="file"
                    accept="image/png,image/jpeg,image/webp,image/gif"
                    class="hidden"
                    @change="onFile"
                />
                <button
                    type="button"
                    class="border-border hover:border-border-hover rounded-lg border px-2.5 py-1.5
                        text-xs text-white disabled:opacity-40"
                    :disabled="logoBusy"
                    @click="fileEl?.click()"
                >
                    {{ logo.logo_version ? 'Replace the image' : 'Upload an image' }}
                </button>
                <button
                    v-if="logo.logo_version"
                    type="button"
                    class="text-dim text-xs hover:text-white disabled:opacity-40"
                    :disabled="logoBusy"
                    @click="removeLogo"
                >
                    Remove
                </button>
                <span v-if="logoError" class="text-lava text-xs">{{ logoError }}</span>
            </div>
            <p v-else class="text-dim text-[11px]">
                An image can replace the icon once the channel is created.
            </p>
        </div>

        <div v-if="scope === 'instance'">
            <span :class="label">Who sees it</span>
            <div class="flex flex-wrap gap-4 text-xs text-white">
                <label class="flex items-center gap-1.5">
                    <input
                        v-model="draft.audience"
                        type="radio"
                        value="everyone"
                        class="accent-lava"
                    />
                    Everyone
                </label>
                <label class="flex items-center gap-1.5">
                    <input
                        v-model="draft.audience"
                        type="radio"
                        value="roles"
                        class="accent-lava"
                    />
                    Some roles
                </label>
            </div>
            <div v-if="draft.audience === 'roles'" class="mt-2 flex flex-wrap gap-3">
                <label
                    v-for="r in roles"
                    :key="r"
                    class="flex items-center gap-1.5 text-xs text-white"
                >
                    <input v-model="draft.roles" type="checkbox" :value="r" class="accent-lava" />
                    {{ r }}
                </label>
            </div>
        </div>
    </section>
</template>
