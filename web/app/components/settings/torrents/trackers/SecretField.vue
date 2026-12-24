<script setup lang="ts">
// A write-only secret (user name, password, cookies): never shown. undefined = keep the saved
// one, a text = replace it, "" = clear it ("Clear" button). `plain` shows the typed text.
const model = defineModel<string | undefined>({ required: true });
const props = defineProps<{
    label: string;
    hint?: string;
    saved: boolean;
    multiline?: boolean;
    plain?: boolean;
    autocomplete?: string;
}>();

const placeholder = computed(() => {
    if (model.value === '' && props.saved) return 'Will be cleared on save';
    return props.saved ? 'Saved (type to replace)' : 'Not set';
});
const text = computed({
    get: () => model.value ?? '',
    set: (v: string) => (model.value = v === '' && props.saved ? undefined : v),
});
</script>

<template>
    <div class="text-dim space-y-1.5 text-[13px]">
        <div class="flex items-center justify-between gap-2">
            <span class="text-sm font-medium text-white">{{ label }}</span>
            <span class="flex items-center gap-2">
                <button
                    v-if="model !== undefined"
                    type="button"
                    class="hover:text-white"
                    @click="model = undefined"
                >
                    {{ saved ? 'Keep saved' : 'Reset' }}
                </button>
                <button
                    v-if="saved && model !== ''"
                    type="button"
                    class="hover:text-lava"
                    @click="model = ''"
                >
                    Clear
                </button>
            </span>
        </div>
        <p v-if="hint">{{ hint }}</p>
        <textarea
            v-if="multiline"
            v-model="text"
            :aria-label="label"
            rows="3"
            spellcheck="false"
            autocomplete="off"
            :placeholder="placeholder"
            class="settings-input h-auto w-full py-2 font-mono"
        />
        <input
            v-else
            v-model="text"
            :aria-label="label"
            :type="plain ? 'text' : 'password'"
            spellcheck="false"
            :autocomplete="autocomplete ?? (plain ? 'off' : 'new-password')"
            :placeholder="placeholder"
            class="settings-input w-full"
        />
    </div>
</template>
