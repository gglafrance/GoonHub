<script setup lang="ts">
import type { ParsingRule, ParsingRuleType } from '~/types/parsing-rules';
import { RULE_TYPE_INFO } from '~/types/parsing-rules';

const props = defineProps<{
    rule: ParsingRule;
    index: number;
    isDragging?: boolean;
}>();

const emit = defineEmits<{
    update: [rule: ParsingRule];
    delete: [];
    toggle: [];
}>();

const { validateRegex } = useParsingRulesEngine();

const ruleInfo = computed(() => RULE_TYPE_INFO[props.rule.type as ParsingRuleType]);
const regexError = ref<string | null>(null);

function updateConfig<K extends keyof ParsingRule['config']>(
    key: K,
    value: ParsingRule['config'][K],
) {
    const updated: ParsingRule = {
        ...props.rule,
        config: { ...props.rule.config, [key]: value },
    };

    // Validate regex if this is a regex_remove rule
    if (key === 'pattern' && props.rule.type === 'regex_remove') {
        const validation = validateRegex(value as string);
        regexError.value = validation.valid ? null : (validation.error ?? 'Invalid regex');
    }

    emit('update', updated);
}

function toggleEnabled() {
    emit('toggle');
}

const bracketModes = [
    { value: false, label: 'With their content' },
    { value: true, label: 'Brackets only' },
];
const caseTypes = [
    { value: 'lower' as const, label: 'lowercase' },
    { value: 'upper' as const, label: 'UPPERCASE' },
    { value: 'title' as const, label: 'Title Case' },
];
</script>

<template>
    <div
        class="flex items-start gap-3 px-4 py-3 transition-colors sm:px-5"
        :class="isDragging ? 'bg-lava/8' : 'hover:bg-white/[0.02]'"
    >
        <Icon
            name="heroicons:bars-2"
            size="16"
            class="text-dim mt-0.5 shrink-0 cursor-grab active:cursor-grabbing max-sm:hidden!"
        />
        <div class="min-w-0 flex-1" :class="{ 'opacity-50': !rule.enabled }">
            <div class="text-sm font-medium text-white">
                <span class="text-dim mr-1 tabular-nums">{{ index + 1 }}.</span>
                {{ ruleInfo.label }}
            </div>
            <p v-if="!ruleInfo.hasConfig" class="text-dim mt-0.5 text-[13px]">
                {{ ruleInfo.description }}
            </p>

            <!-- On phones, the options use the width under the buttons too -->
            <div v-else class="mt-2 max-sm:mt-4 max-sm:-mr-[5.75rem]">
                <UiSegmented
                    v-if="rule.type === 'remove_brackets'"
                    class="w-fit"
                    label="Brackets"
                    :model-value="!!rule.config.keepContent"
                    :options="bracketModes"
                    @update:model-value="updateConfig('keepContent', $event)"
                />

                <template v-else-if="rule.type === 'regex_remove'">
                    <input
                        :value="rule.config.pattern || ''"
                        type="text"
                        placeholder="Regular expression"
                        aria-label="Regular expression"
                        class="settings-input w-full font-mono text-[13px]"
                        :class="{ 'border-lava!': regexError }"
                        @input="updateConfig('pattern', ($event.target as HTMLInputElement).value)"
                    />
                    <p v-if="regexError" class="text-lava mt-1 text-[13px]">{{ regexError }}</p>
                </template>

                <div
                    v-else-if="rule.type === 'text_replace'"
                    class="flex flex-wrap items-center gap-2"
                >
                    <input
                        :value="rule.config.find || ''"
                        type="text"
                        placeholder="Find"
                        aria-label="Find"
                        class="settings-input min-w-0 flex-1 basis-28"
                        @input="updateConfig('find', ($event.target as HTMLInputElement).value)"
                    />
                    <Icon name="heroicons:arrow-right" size="16" class="text-dim shrink-0" />
                    <input
                        :value="rule.config.replace || ''"
                        type="text"
                        placeholder="Replace with"
                        aria-label="Replace with"
                        class="settings-input min-w-0 flex-1 basis-28"
                        @input="updateConfig('replace', ($event.target as HTMLInputElement).value)"
                    />
                    <label class="flex cursor-pointer items-center gap-2 text-[13px] text-white">
                        <input
                            type="checkbox"
                            class="accent-lava h-4 w-4"
                            :checked="rule.config.caseSensitive"
                            @change="
                                updateConfig(
                                    'caseSensitive',
                                    ($event.target as HTMLInputElement).checked,
                                )
                            "
                        />
                        Match case
                    </label>
                </div>

                <label
                    v-else-if="rule.type === 'word_length_filter'"
                    class="text-dim flex flex-wrap items-center gap-2 text-[13px]"
                >
                    Remove the words shorter than
                    <input
                        :value="rule.config.minLength || 2"
                        type="number"
                        min="1"
                        max="20"
                        class="settings-input w-20 text-right tabular-nums"
                        @input="
                            updateConfig(
                                'minLength',
                                parseInt(($event.target as HTMLInputElement).value) || 2,
                            )
                        "
                    />
                    characters
                </label>

                <UiSegmented
                    v-else-if="rule.type === 'case_normalize'"
                    class="w-fit"
                    label="Case"
                    :model-value="rule.config.caseType ?? 'lower'"
                    :options="caseTypes"
                    @update:model-value="updateConfig('caseType', $event)"
                />
            </div>
        </div>
        <button
            type="button"
            title="Delete the rule"
            class="text-dim hover:text-lava flex h-8 w-8 shrink-0 items-center justify-center
                rounded-lg transition-colors hover:bg-white/8"
            @click="$emit('delete')"
        >
            <Icon name="heroicons:trash" size="16" />
        </button>
        <UiToggle
            class="mt-1.5"
            :model-value="rule.enabled"
            :aria-label="`${ruleInfo.label} on`"
            @update:model-value="toggleEnabled"
        />
    </div>
</template>
