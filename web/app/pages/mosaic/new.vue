<script setup lang="ts">
// Unsaved mosaic (docs/MOSAIC.md): its state is in the URL (`t`, `a`, `mv`, `f`), so it can be
// bookmarked and shared; the "Mosaic" buttons of the selection bar, the playlists and the
// marker labels open it. "Save as mosaic" keeps it on the account (mosaic:save).
definePageMeta({ middleware: ['auth'], permissions: ['mosaic:use'] });
useHead({ title: 'Mosaic' });

const router = useRouter();
const store = useMosaicsStore();
const mosaic = useMosaic();
useMosaicUrlState(mosaic);

const saving = ref(false);
const saveError = ref('');

const saveAsMosaic = async () => {
    if (saving.value) return;
    saving.value = true;
    saveError.value = '';
    try {
        const body = mosaicStateBody({ name: '', ...mosaic.snapshot() }, 0);
        const created = await useApiMosaics().createMosaic({
            tiles: body.tiles,
            master_volume: body.master_volume,
            focus_index: body.focus_index,
            layout: body.layout,
        });
        store.upsert(created);
        await router.replace(mosaicPath(created.uuid));
    } catch (e) {
        if (isMosaicLimitError(e)) saveError.value = 'Too many mosaics: delete one first';
        else saveError.value = e instanceof Error ? e.message : 'Failed to save';
    } finally {
        saving.value = false;
    }
};
</script>

<template>
    <MosaicPlayer :mosaic="mosaic">
        <template #title>
            <NuxtLink
                :to="MOSAIC_HUB_PATH"
                class="text-dim hover:text-lava shrink-0 transition-colors"
                title="All mosaics"
                aria-label="All mosaics"
            >
                <Icon name="heroicons:arrow-left" size="14" />
            </NuxtLink>
            <h1 class="text-sm font-semibold text-white">Mosaic</h1>
            <span
                class="text-dim rounded border border-white/10 px-1.5 text-[10px]"
                title="Its link keeps it: save it to find it in your mosaics"
            >
                Not saved
            </span>
            <button
                v-if="store.canSave"
                type="button"
                class="bg-lava hover:bg-lava-glow flex h-7 shrink-0 items-center gap-1.5 self-center
                    rounded-lg px-2.5 text-xs font-semibold text-white transition-all
                    disabled:opacity-50"
                :disabled="saving"
                title="Keep this mosaic on your account"
                @click="saveAsMosaic"
            >
                <Icon name="heroicons:bookmark" size="13" />
                <span class="hidden sm:inline">Save as mosaic</span>
                <span class="sm:hidden">Save</span>
            </button>
            <span v-if="saveError" class="text-lava text-[11px]">{{ saveError }}</span>
        </template>
    </MosaicPlayer>
</template>
