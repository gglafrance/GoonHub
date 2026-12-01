<script setup lang="ts">
// Sources of the Add dialog: .torrent files (drop zone, picker) and magnet links.
defineProps<{ busy: boolean }>();
const emit = defineEmits<{ inspect: [files: File[], magnets: string[]] }>();

const magnetText = ref('');
const dragging = ref(false);
const picker = ref<HTMLInputElement | null>(null);

function torrentFiles(list: FileList | null | undefined): File[] {
    return [...(list ?? [])].filter((f) => f.name.toLowerCase().endsWith('.torrent'));
}

function onDrop(e: DragEvent) {
    dragging.value = false;
    const files = torrentFiles(e.dataTransfer?.files);
    const text = e.dataTransfer?.getData('text/plain') ?? '';
    const magnets = parseMagnets(text);
    if (files.length || magnets.length) emit('inspect', files, magnets);
}

function onPick(e: Event) {
    const input = e.target as HTMLInputElement;
    const files = torrentFiles(input.files);
    if (files.length) emit('inspect', files, []);
    input.value = '';
}

function inspectMagnets() {
    const magnets = parseMagnets(magnetText.value);
    if (!magnets.length) return;
    emit('inspect', [], magnets);
    magnetText.value = '';
}
</script>

<template>
    <div class="grid gap-3 md:grid-cols-2">
        <button
            type="button"
            class="flex min-h-28 flex-col items-center justify-center gap-1.5 rounded-lg border
                border-dashed p-4 text-xs transition-colors"
            :class="
                dragging
                    ? 'border-lava/60 bg-lava/5 text-white'
                    : 'border-border text-dim hover:border-lava/30 hover:text-white'
            "
            :disabled="busy"
            @click="picker?.click()"
            @dragover.prevent="dragging = true"
            @dragleave="dragging = false"
            @drop.prevent.stop="onDrop"
        >
            <Icon name="heroicons:arrow-up-tray" size="20" />
            Drop .torrent files here or click to choose
            <input
                ref="picker"
                type="file"
                accept=".torrent,application/x-bittorrent"
                multiple
                class="hidden"
                @change="onPick"
            />
        </button>
        <div class="flex flex-col gap-1.5">
            <textarea
                v-model="magnetText"
                rows="4"
                placeholder="Magnet links, one per line"
                class="border-border bg-surface focus:border-lava/40 w-full flex-1 rounded-lg border
                    px-2 py-1.5 font-mono text-[11px] text-white outline-none"
            />
            <button
                type="button"
                class="border-border text-muted hover:border-lava/30 self-end rounded-md border px-3
                    py-1 text-[11px] hover:text-white disabled:opacity-40"
                :disabled="busy || !magnetText.trim()"
                @click="inspectMagnets"
            >
                Read magnet links
            </button>
        </div>
    </div>
</template>
