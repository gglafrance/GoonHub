<script setup lang="ts">
import type { TvSlot } from '~/types/tv';

// Time slots of a TV channel: other rules at some hours of some days. The first slot that covers
// an instant wins; the channel's own rules apply the rest of the time.
const slots = defineModel<TvSlot[]>({ required: true });
defineProps<{ timeZone: string }>();

const set = (index: number, patch: Partial<TvSlot>) => {
    slots.value = slots.value.map((s, i) => (i === index ? { ...s, ...patch } : s));
};
const add = () => {
    slots.value = [
        ...slots.value,
        {
            name: '',
            days: [0, 1, 2, 3, 4, 5, 6],
            start: '22:00',
            end: '06:00',
            rules: { filters: {}, order: 'random' },
        },
    ];
};
const remove = (index: number) => {
    slots.value = slots.value.filter((_, i) => i !== index);
};
const toggleDay = (index: number, day: number) => {
    const days = slots.value[index]!.days;
    set(index, { days: days.includes(day) ? days.filter((d) => d !== day) : [...days, day] });
};
const text = (e: Event) => (e.target as HTMLInputElement).value;

const input = 'settings-input';
</script>

<template>
    <section class="settings-panel space-y-4 p-4 sm:p-5">
        <div class="flex items-start gap-3">
            <div class="min-w-0 flex-1">
                <h4 class="text-sm font-semibold text-white">Time slots</h4>
                <p class="text-dim text-[13px]">
                    Other videos at some hours, in the time zone of the TV ({{ timeZone }}). When
                    two slots overlap, the first one wins.
                </p>
            </div>
            <button type="button" class="settings-button shrink-0" @click="add">Add a slot</button>
        </div>

        <div
            v-for="(slot, i) in slots"
            :key="i"
            class="border-border space-y-3 rounded-xl border p-3"
        >
            <div class="flex flex-wrap items-center gap-2">
                <input
                    :value="slot.name"
                    maxlength="60"
                    placeholder="Name (optional)"
                    aria-label="Name of the slot"
                    class="w-36"
                    :class="input"
                    @input="set(i, { name: text($event) })"
                />
                <input
                    type="time"
                    required
                    aria-label="Start"
                    :value="slot.start"
                    :class="input"
                    @change="set(i, { start: text($event) })"
                />
                <span class="text-dim text-[13px]">to</span>
                <input
                    type="time"
                    required
                    aria-label="End"
                    :value="slot.end"
                    :class="input"
                    @change="set(i, { end: text($event) })"
                />
                <span v-if="slot.end <= slot.start" class="text-dim text-[13px]">next day</span>
                <button
                    type="button"
                    class="text-dim ml-auto hover:text-white"
                    title="Remove the slot"
                    aria-label="Remove the slot"
                    @click="remove(i)"
                >
                    <Icon name="heroicons:trash" size="15" />
                </button>
            </div>
            <div class="flex flex-wrap gap-1">
                <button
                    v-for="d in TV_WEEKDAYS"
                    :key="d.value"
                    type="button"
                    class="rounded-md border px-2 py-1 text-[13px] transition-colors"
                    :class="
                        slot.days.includes(d.value)
                            ? 'border-lava/40 bg-lava/15 text-white'
                            : 'border-border text-dim hover:text-white'
                    "
                    :aria-pressed="slot.days.includes(d.value)"
                    @click="toggleDay(i, d.value)"
                >
                    {{ d.label }}
                </button>
            </div>
            <TvManageRules
                :model-value="slot.rules"
                @update:model-value="set(i, { rules: $event })"
            />
        </div>
    </section>
</template>
