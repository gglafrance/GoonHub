<script setup lang="ts">
import type { TierList } from '~/types/tierLists';

// The list as an image, made in the browser: a preview, then download or copy.
const props = defineProps<{ list: TierList }>();
const emit = defineEmits<{ close: [] }>();
const { items } = useTierListEditorContext();

const canvas = ref<HTMLCanvasElement | null>(null);
const names = ref(true);
const withTitle = ref(true);
const drawing = ref(true);
const progress = ref('');
const error = ref('');
const copied = ref(false);
const canCopy = typeof ClipboardItem !== 'undefined' && !!navigator.clipboard?.write;

let seq = 0;
async function draw() {
    const mine = ++seq;
    drawing.value = true;
    error.value = '';
    copied.value = false;
    // Drawn aside: options changed while it loads must not mix two drawings
    const target = document.createElement('canvas');
    try {
        await drawTierList(
            target,
            props.list.item_type,
            props.list.tiers,
            items.value,
            {
                width: 1280,
                names: names.value,
                title: withTitle.value ? props.list.name : '',
                subtitle: withTitle.value ? `By ${props.list.owner.username}` : '',
            },
            (loaded, total) => {
                if (mine === seq) progress.value = `${loaded}/${total}`;
            },
        );
        if (mine !== seq || !canvas.value) return;
        canvas.value.width = target.width;
        canvas.value.height = target.height;
        canvas.value.getContext('2d')?.drawImage(target, 0, 0);
    } catch (e) {
        if (mine === seq) error.value = e instanceof Error ? e.message : 'Failed to draw';
    } finally {
        if (mine === seq) drawing.value = false;
    }
}
onMounted(draw);
watch([names, withTitle], draw);

const blob = () =>
    new Promise<Blob>((resolve, reject) => {
        canvas.value?.toBlob(
            (b) => (b ? resolve(b) : reject(new Error('The image could not be made'))),
            'image/png',
        );
    });

async function download() {
    try {
        const url = URL.createObjectURL(await blob());
        const a = document.createElement('a');
        a.href = url;
        a.download = tierImageFileName(props.list.name);
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 10_000);
    } catch (e) {
        error.value = e instanceof Error ? e.message : 'Failed to save the image';
    }
}
async function copy() {
    try {
        await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob() })]);
        copied.value = true;
    } catch {
        error.value = 'This browser refused to copy the image: download it instead.';
    }
}
</script>

<template>
    <DuelsModal title="Export as an image" icon="heroicons:photo" wide @close="emit('close')">
        <div class="mb-3 flex flex-wrap gap-4 text-xs text-white/80">
            <label class="flex items-center gap-2"><UiToggle v-model="names" /> Names</label>
            <label class="flex items-center gap-2">
                <UiToggle v-model="withTitle" /> Title and author
            </label>
        </div>
        <UiErrorAlert v-if="error" :message="error" class="mb-3" />
        <div class="relative min-h-40 overflow-hidden rounded-lg bg-black/40">
            <canvas ref="canvas" class="block w-full" :class="{ 'opacity-30': drawing }" />
            <div v-if="drawing" class="absolute inset-0 flex items-center justify-center">
                <LoadingSpinner :label="progress || 'Loading...'" />
            </div>
        </div>
        <template #footer>
            <button
                v-if="canCopy"
                type="button"
                class="border-border text-dim rounded-lg border px-3 py-1.5 text-xs hover:text-white
                    disabled:opacity-50"
                :disabled="drawing"
                @click="copy"
            >
                {{ copied ? 'Copied' : 'Copy' }}
            </button>
            <button
                type="button"
                class="bg-lava hover:bg-lava-glow rounded-lg px-3 py-1.5 text-xs font-semibold
                    text-white disabled:opacity-50"
                :disabled="drawing || !!error"
                @click="download"
            >
                Download
            </button>
        </template>
    </DuelsModal>
</template>
