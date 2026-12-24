<script setup lang="ts">
import type { DuelMode, ItemPool, PoolPreview, RankedType } from '~/types/duels';

// Starts duels: what is compared, taken from where, endless or a tournament.
const type = defineModel<RankedType>('type', { required: true });

const store = useDuelsStore();
const api = useApiDuels();
const router = useRouter();

const pool = ref<ItemPool | null>(null);
const preview = ref<PoolPreview | null>(null);
const mode = ref<DuelMode>('endless');
const size = ref(16);
const seeded = ref(false);
const starting = ref(false);
const error = ref('');

const sizes = computed(() => store.config?.bracket_sizes ?? [8, 16, 32]);
const needed = computed(() => (mode.value === 'bracket' ? size.value : 2));
const tooFew = computed(() => !!preview.value && preview.value.items < needed.value);
const ready = computed(() => poolComplete(type.value, pool.value) && !tooFew.value);

async function start() {
    if (!ready.value || starting.value || !pool.value) return;
    starting.value = true;
    error.value = '';
    try {
        const session = await api.startSession({
            item_type: type.value,
            mode: mode.value,
            pool: pool.value,
            ...(mode.value === 'bracket' ? { size: size.value, seeded: seeded.value } : {}),
        });
        await router.push(`/duels/${session.uuid}`);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to start';
    } finally {
        starting.value = false;
    }
}
const chip = (on: boolean) => [
    'rounded-lg border px-3 py-1.5 text-xs font-medium transition-colors',
    on ? 'border-lava/50 bg-lava/10 text-lava' : 'border-border text-dim hover:text-white',
];
</script>

<template>
    <section class="glass-panel space-y-4 p-4 sm:p-5">
        <h2 class="text-sm font-semibold text-white">New duels</h2>
        <DuelsTypeTabs v-model="type" />
        <div>
            <h3 class="text-dim mb-2 text-[11px] font-semibold tracking-wide uppercase">From</h3>
            <DuelsPoolPicker
                v-model="pool"
                :type="type"
                :max="store.config?.max_pool_items ?? 1000"
                @preview="preview = $event"
            />
        </div>
        <div>
            <h3 class="text-dim mb-2 text-[11px] font-semibold tracking-wide uppercase">Mode</h3>
            <div class="flex flex-wrap items-center gap-1.5">
                <button
                    type="button"
                    :class="chip(mode === 'endless')"
                    :aria-pressed="mode === 'endless'"
                    @click="mode = 'endless'"
                >
                    Endless
                </button>
                <button
                    v-for="n in sizes"
                    :key="n"
                    type="button"
                    :class="chip(mode === 'bracket' && size === n)"
                    :aria-pressed="mode === 'bracket' && size === n"
                    @click="
                        mode = 'bracket';
                        size = n;
                    "
                >
                    Tournament of {{ n }}
                </button>
            </div>
            <p class="text-dim mt-2 text-xs">
                {{
                    mode === 'endless'
                        ? 'Pairs come as long as you like, the most useful for your ranking first.'
                        : `${size} entrants, ${size - 1} matches, one winner.`
                }}
            </p>
            <label
                v-if="mode === 'bracket'"
                class="mt-2 flex items-center gap-2 text-xs text-white/80"
            >
                <UiToggle v-model="seeded" />
                Take the best ranked and keep them apart until the end
            </label>
        </div>
        <UiErrorAlert v-if="error" :message="error" />
        <div class="flex items-center gap-3">
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-2 text-xs font-semibold
                    text-white transition-colors disabled:cursor-not-allowed disabled:opacity-50"
                :disabled="!ready || starting"
                @click="start"
            >
                {{ starting ? 'Starting...' : 'Start' }}
            </button>
            <span v-if="tooFew" class="text-dim text-xs">
                At least {{ rankedCount(needed, type) }} needed
            </span>
        </div>
    </section>
</template>
