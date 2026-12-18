<script setup lang="ts">
// One Discord embed of the preview: title, description with links, fields, footer and the
// images. Attached images ("attachment://...") are shown as placeholders: the preview uses
// sample data, the real messages carry the covers.
import type { DiscordEmbed } from '~/types/webhooks';

const props = defineProps<{ embed: DiscordEmbed }>();

// External images may be refused (CSP, dead link): nothing instead
const thumbFailed = ref(false);
const imageFailed = ref(false);
watch(
    () => [props.embed.thumbnail?.url, props.embed.image?.url],
    () => {
        thumbFailed.value = false;
        imageFailed.value = false;
    },
);
const lines = computed(() => (props.embed.description ?? '').split('\n'));
</script>

<template>
    <div
        class="rounded border-l-4 bg-[#2b2d31] p-3"
        :style="{ borderColor: discordColorHex(embed.color) }"
    >
        <div class="flex gap-3">
            <div class="min-w-0 flex-1 space-y-1">
                <p v-if="embed.title" class="font-semibold break-words">
                    <a
                        v-if="embed.url"
                        :href="embed.url"
                        target="_blank"
                        rel="noopener noreferrer"
                        class="text-[#00a8fc] hover:underline"
                    >
                        {{ embed.title }}
                    </a>
                    <span v-else class="text-white">{{ embed.title }}</span>
                </p>
                <div v-if="embed.description" class="text-[12px] break-words text-[#dbdee1]">
                    <p v-for="(line, i) in lines" :key="i" class="min-h-[1em]">
                        <template v-for="(seg, j) in discordSegments(line)" :key="j">
                            <a
                                v-if="seg.href"
                                :href="seg.href"
                                target="_blank"
                                rel="noopener noreferrer"
                                class="text-[#00a8fc] hover:underline"
                                >{{ seg.text }}</a
                            >
                            <template v-else>{{ seg.text }}</template>
                        </template>
                    </p>
                </div>
                <div v-if="embed.fields?.length" class="grid grid-cols-3 gap-x-3 gap-y-1.5 pt-1">
                    <div
                        v-for="(f, i) in embed.fields"
                        :key="i"
                        :class="f.inline ? '' : 'col-span-3'"
                    >
                        <div class="text-[11px] font-semibold text-white">{{ f.name }}</div>
                        <div class="text-[11px] break-words text-[#dbdee1]">
                            {{ unescapeDiscord(f.value).replace(/`/g, '') }}
                        </div>
                    </div>
                </div>
                <template v-if="embed.image && !imageFailed">
                    <div
                        v-if="isAttachedImage(embed.image.url)"
                        class="mt-1 flex aspect-video w-full items-center justify-center gap-1.5
                            rounded bg-[#1e1f22] text-[10px] text-[#949ba4]"
                    >
                        <Icon name="heroicons:photo" size="16" />
                        Cover
                    </div>
                    <img
                        v-else
                        :src="embed.image.url"
                        alt=""
                        class="mt-1 max-h-48 w-full rounded object-cover"
                        referrerpolicy="no-referrer"
                        @error="imageFailed = true"
                    />
                </template>
                <p v-if="embed.footer" class="pt-1 text-[10px] text-[#949ba4]">
                    {{ embed.footer.text }}
                    <template v-if="embed.timestamp">
                        · <UiFormattedDate :datetime="embed.timestamp" time />
                    </template>
                </p>
            </div>
            <template v-if="embed.thumbnail && !thumbFailed">
                <div
                    v-if="isAttachedImage(embed.thumbnail.url)"
                    class="flex h-16 w-16 shrink-0 items-center justify-center rounded bg-[#1e1f22]
                        text-[#949ba4]"
                    title="Cover"
                >
                    <Icon name="heroicons:photo" size="18" />
                </div>
                <img
                    v-else
                    :src="embed.thumbnail.url"
                    alt=""
                    class="h-16 w-16 shrink-0 rounded object-cover"
                    referrerpolicy="no-referrer"
                    @error="thumbFailed = true"
                />
            </template>
        </div>
    </div>
</template>
