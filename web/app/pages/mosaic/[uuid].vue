<script setup lang="ts">
// A saved mosaic (docs/MOSAIC.md): its tiles, order, sound, big tile and name are saved on the
// account a moment after each change, and changes made elsewhere (another tab adding a tile
// with "Add to mosaic", another device) show up live, the other tiles going on playing.
definePageMeta({
    middleware: ['auth'],
    // the middleware takes any of the list: the API needs mosaic:use too
    permissions: ['mosaic:save'],
    // one page instance per mosaic
    key: (route) => route.path,
});

const route = useRoute();
const router = useRouter();
const store = useMosaicsStore();
const uuid = String(route.params.uuid ?? '');

const mosaic = useMosaic();
const sync = useMosaicServerSync(mosaic, uuid);
useHead({ title: computed(() => sync.name.value || 'Mosaic') });

const keeping = ref(false);

// Deleted elsewhere (or never existed): keep what plays as a new mosaic
const keepAsNew = async () => {
    if (keeping.value) return;
    keeping.value = true;
    const body = mosaicStateBody({ name: sync.name.value, ...mosaic.snapshot() }, 0);
    try {
        const created = await useApiMosaics().createMosaic({
            name: body.name,
            tiles: body.tiles,
            master_volume: body.master_volume,
            focus_index: body.focus_index,
            layout: body.layout,
        });
        store.upsert(created);
        await router.replace(mosaicPath(created.uuid));
    } catch {
        keeping.value = false;
    }
};
</script>

<template>
    <div class="relative">
        <MosaicPlayer :mosaic="mosaic">
            <template #title>
                <MosaicSavedTitle
                    :name="sync.name.value"
                    :status="sync.status.value"
                    :error="sync.errorText.value"
                    :changed-elsewhere="sync.changedElsewhere.value"
                    @rename="sync.rename"
                    @retry="sync.retry"
                />
            </template>
        </MosaicPlayer>

        <div
            v-if="sync.status.value === 'loading' && mosaic.tiles.value.length === 0"
            class="absolute inset-0 flex items-center justify-center"
        >
            <LoadingSpinner label="Loading the mosaic..." />
        </div>

        <!-- Deleted in another tab or device, or not one of the user's mosaics -->
        <div
            v-if="sync.status.value === 'missing'"
            class="bg-void/80 absolute inset-0 z-20 flex items-center justify-center p-4
                backdrop-blur-sm"
        >
            <div class="border-border bg-panel max-w-sm rounded-xl border p-5 text-center">
                <Icon name="heroicons:exclamation-triangle" size="22" class="text-lava" />
                <h2 class="mt-2 text-sm font-semibold text-white">This mosaic is gone</h2>
                <p class="text-dim mt-1 text-xs">
                    It was deleted, maybe in another tab, or it is not one of your mosaics.
                </p>
                <div class="mt-4 flex justify-center gap-2">
                    <NuxtLink
                        :to="MOSAIC_HUB_PATH"
                        class="border-border text-dim rounded-lg border px-3 py-1.5 text-xs
                            hover:text-white"
                    >
                        All mosaics
                    </NuxtLink>
                    <button
                        v-if="mosaic.tiles.value.length > 0"
                        type="button"
                        class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs
                            font-semibold text-white disabled:opacity-50"
                        :disabled="keeping"
                        @click="keepAsNew"
                    >
                        Keep as a new mosaic
                    </button>
                </div>
            </div>
        </div>
    </div>
</template>
