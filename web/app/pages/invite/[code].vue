<script setup lang="ts">
// Public invite page (docs/INVITES.md): who invites, then the sign-up form. Works without a
// session (no auth middleware), like /login.
import type { InvitePreview } from '~/types/invites';
import type { InviteErrorState } from '~/utils/invites';

useHead({ title: 'Invitation' });
useSeoMeta({
    title: 'Invitation',
    ogTitle: 'Invitation - GoonHub',
    description: 'You were invited to create an account',
    ogDescription: 'You were invited to create an account',
    robots: 'noindex, nofollow',
});

const route = useRoute();
const authStore = useAuthStore();
const { fetchInvitePreview } = useApiInvites();

const code = computed(() => String(route.params.code ?? ''));
const loading = ref(true);
const preview = ref<InvitePreview | null>(null);
const failure = ref<InviteErrorState | null>(null);

const load = async () => {
    loading.value = true;
    failure.value = null;
    try {
        preview.value = await fetchInvitePreview(code.value);
    } catch (e: unknown) {
        preview.value = null;
        failure.value =
            e instanceof InviteApiError
                ? inviteErrorState(e.code, e.status)
                : inviteErrorState(undefined, 0);
    } finally {
        loading.value = false;
    }
};

onMounted(load);

const inviterName = computed(
    () => preview.value?.inviter.display_name || preview.value?.inviter.username || '',
);
const initial = computed(() => (inviterName.value[0] ?? '?').toUpperCase());

// The invite became unusable while filling the form (used up meanwhile...)
const onFinalError = (state: InviteErrorState) => {
    preview.value = null;
    failure.value = state;
};
</script>

<template>
    <div
        class="relative flex min-h-[calc(100svh-3.1rem)] items-center justify-center px-5 py-12
            sm:min-h-[calc(100vh-3.1rem)] sm:px-4"
    >
        <div class="relative z-10 mx-auto w-full max-w-96">
            <div class="mb-7 text-center">
                <h1 class="text-[22px] font-bold tracking-tight text-white sm:text-xl">
                    GOON<span class="text-lava">HUB</span>
                </h1>
                <p class="text-dim mt-1.5 text-[13px] sm:text-xs">Invitation</p>
            </div>

            <div v-if="loading" class="flex justify-center py-10">
                <UiLoadingSpinner />
            </div>

            <!-- Expired, used up, revoked, invalid, disabled -->
            <div v-else-if="failure" class="glass-panel border-border border p-6 text-center">
                <div
                    class="bg-lava/8 border-lava/15 mx-auto mb-4 flex h-11 w-11 items-center
                        justify-center rounded-full border"
                >
                    <Icon name="heroicons:link-slash" class="text-lava h-5 w-5" />
                </div>
                <h2 class="text-sm font-semibold text-white">{{ failure.title }}</h2>
                <p class="text-muted mt-2 text-xs leading-relaxed">{{ failure.message }}</p>
                <NuxtLink
                    to="/login"
                    class="text-dim mt-5 inline-block text-xs transition-colors hover:text-white"
                >
                    Already have an account? Sign in
                </NuxtLink>
            </div>

            <div v-else-if="preview" class="glass-panel border-border border p-6">
                <div class="mb-5 flex items-center gap-3">
                    <div
                        class="bg-lava/10 border-lava/20 text-lava flex h-10 w-10 shrink-0
                            items-center justify-center rounded-full border text-sm font-semibold"
                    >
                        {{ initial }}
                    </div>
                    <div class="min-w-0">
                        <p class="truncate text-sm text-white">
                            <span class="font-semibold">{{ inviterName }}</span>
                            invited you
                        </p>
                        <p
                            v-if="preview.inviter.display_name"
                            class="text-dim truncate text-[11px]"
                        >
                            @{{ preview.inviter.username }}
                        </p>
                    </div>
                </div>

                <ul class="text-muted mb-5 space-y-1.5 text-[11px]">
                    <li v-if="preview.auto_friend" class="flex items-center gap-1.5">
                        <Icon name="heroicons:user-plus" class="text-emerald h-3.5 w-3.5" />
                        You and {{ inviterName }} will be friends.
                    </li>
                    <li v-if="preview.expires_at" class="flex items-center gap-1.5">
                        <Icon name="heroicons:clock" class="h-3.5 w-3.5 opacity-60" />
                        <span>
                            This invite expires
                            <NuxtTime :datetime="preview.expires_at" relative />.
                        </span>
                    </li>
                </ul>

                <div
                    v-if="authStore.user"
                    class="mb-4 rounded-lg border border-amber-400/20 bg-amber-400/5 px-3 py-2
                        text-[11px] text-amber-300"
                >
                    You are signed in as {{ authStore.user.username }}. Creating an account here
                    signs you in with the new account instead.
                </div>

                <InviteSignupForm :code="code" :preview="preview" @final-error="onFinalError" />
            </div>
        </div>
    </div>
</template>
