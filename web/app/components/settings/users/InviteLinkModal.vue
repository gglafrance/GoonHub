<script setup lang="ts">
import type { CreatedInvite } from '~/types/invites';

// The link of a new invite, shown only once (the server keeps a hash of its code).
const props = defineProps<{
    created: CreatedInvite | null;
}>();

const emit = defineEmits<{
    close: [];
}>();

const { copied, manualText, copy, dismiss } = useClipboard();

const link = computed(() =>
    props.created && import.meta.client
        ? inviteLink(window.location.origin, props.created.code)
        : '',
);

watch(
    () => props.created,
    () => {
        copied.value = false;
        dismiss();
    },
);
</script>

<template>
    <Teleport to="body">
        <div
            v-if="created"
            class="fixed inset-0 z-50 flex items-center justify-center bg-black/70 px-4
                backdrop-blur-sm"
        >
            <div class="glass-panel border-border w-full max-w-lg border p-6">
                <h3 class="mb-1 text-sm font-semibold text-white">Invite link</h3>
                <p class="text-dim mb-4 text-[11px]">
                    Shown only now: the server keeps a hash of it. Copy it and send it to the person
                    you invite.
                </p>
                <div
                    class="border-border bg-void/80 rounded-lg border px-3 py-2.5 font-mono text-xs
                        break-all text-white select-all"
                >
                    {{ link }}
                </div>
                <p v-if="manualText" class="mt-2 text-[11px] text-amber-400">
                    The browser blocked copying here: select the link above and copy it by hand.
                </p>
                <p class="text-dim mt-3 text-[11px]">
                    Uses {{ inviteUsesLabel(created.invite) }},
                    <template v-if="created.invite.expires_at">
                        expires <UiFormattedDate :datetime="created.invite.expires_at" time />
                    </template>
                    <template v-else>never expires</template>.
                </p>

                <div class="mt-4 flex justify-end gap-2">
                    <button
                        class="border-border rounded-lg border px-3 py-1.5 text-xs text-white
                            transition-all hover:border-white/20 hover:bg-white/5"
                        @click="copy(link)"
                    >
                        <Icon
                            :name="copied ? 'heroicons:check' : 'heroicons:clipboard-document'"
                            size="13"
                            class="mr-1 inline"
                        />
                        {{ copied ? 'Copied' : 'Copy link' }}
                    </button>
                    <button
                        class="bg-lava hover:bg-lava-glow rounded-lg px-4 py-1.5 text-xs
                            font-semibold text-white transition-all"
                        @click="emit('close')"
                    >
                        Done
                    </button>
                </div>
            </div>
        </div>
    </Teleport>
</template>
