<script setup lang="ts">
// The column templates of a section as miniatures (radio group): a click applies one, the
// blocks of the columns that go join the last one.
const props = defineProps<{ modelValue: string; compact?: boolean }>();
const emit = defineEmits<{ 'update:modelValue': [template: string] }>();
const editor = useProfileEditorContext();

const templates = computed(() => editor.state.value.section_templates);

function onKey(e: KeyboardEvent, index: number) {
    const delta =
        e.key === 'ArrowRight' || e.key === 'ArrowDown'
            ? 1
            : e.key === 'ArrowLeft' || e.key === 'ArrowUp'
              ? -1
              : 0;
    if (!delta) return;
    e.preventDefault();
    const list = templates.value;
    const next = list[(index + delta + list.length) % list.length];
    if (next) {
        emit('update:modelValue', next.id);
        nextTick(() =>
            (e.currentTarget as HTMLElement | null)?.parentElement
                ?.querySelector<HTMLElement>('[aria-checked="true"]')
                ?.focus(),
        );
    }
}
</script>

<template>
    <div class="flex flex-wrap gap-1" role="radiogroup" aria-label="Columns">
        <button
            v-for="(t, i) in templates"
            :key="t.id"
            type="button"
            role="radio"
            :aria-checked="props.modelValue === t.id"
            :tabindex="props.modelValue === t.id ? 0 : -1"
            :title="t.label"
            class="flex items-center gap-1.5 rounded-md border transition-colors"
            :class="[
                props.modelValue === t.id
                    ? 'border-lava/50 bg-lava/10'
                    : 'border-border hover:border-white/25',
                compact ? 'p-1' : 'px-2 py-1.5',
            ]"
            @click="emit('update:modelValue', t.id)"
            @keydown="onKey($event, i)"
        >
            <ProfileEditorTemplateIcon
                :template="t.id"
                :active="props.modelValue === t.id"
                :class="compact ? 'h-3 w-7' : 'h-4 w-10'"
            />
            <span v-if="!compact" class="text-[11px] text-white">{{ t.label }}</span>
        </button>
    </div>
</template>
