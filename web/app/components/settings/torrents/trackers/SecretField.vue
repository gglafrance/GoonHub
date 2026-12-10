<script setup lang="ts">
// A write-only secret (user name, password, cookies): never shown. undefined = keep the saved
// one, a text = replace it, "" = clear it ("Clear" button). `plain` shows the typed text.
const model = defineModel<string | undefined>({ required: true });
const props = defineProps<{
    label: string;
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

const input =
    'border-border bg-surface focus:border-lava/40 w-full rounded-md border px-2.5 py-1.5 text-xs text-white outline-none';
</script>

<template>
    <div class="text-dim space-y-1 text-[11px]">
        <div class="flex items-center justify-between gap-2">
            <span>{{ label }}</span>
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
        <textarea
            v-if="multiline"
            v-model="text"
            rows="3"
            spellcheck="false"
            autocomplete="off"
            :placeholder="placeholder"
            :class="[input, 'font-mono']"
        />
        <input
            v-else
            v-model="text"
            :type="plain ? 'text' : 'password'"
            spellcheck="false"
            :autocomplete="autocomplete ?? (plain ? 'off' : 'new-password')"
            :placeholder="placeholder"
            :class="input"
        />
    </div>
</template>
