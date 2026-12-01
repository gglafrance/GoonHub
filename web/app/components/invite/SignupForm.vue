<script setup lang="ts">
// Sign-up form of the invite page: username (fixed when the invite presets it), password
// following the server policy, then the new account is signed in.
import type { InvitePreview } from '~/types/invites';
import type { InviteErrorState } from '~/utils/invites';

const props = defineProps<{
    code: string;
    preview: InvitePreview;
}>();

const emit = defineEmits<{
    finalError: [state: InviteErrorState];
}>();

const authStore = useAuthStore();
const permissions = useMyPermissions();
const { acceptInvite } = useApiInvites();

const username = ref(props.preview.username ?? '');
const password = ref('');
const confirm = ref('');
const showPassword = ref(false);
const submitting = ref(false);
const error = ref('');
const usernameError = ref('');

const presetUsername = computed(() => props.preview.username !== null);
const policyProblems = computed(() =>
    passwordProblems(password.value, props.preview.password_policy),
);
const usernameIssue = computed(() =>
    username.value.trim()
        ? usernameProblem(
              username.value.trim(),
              props.preview.username_min_length,
              props.preview.username_max_length,
          )
        : null,
);
const mismatch = computed(() => confirm.value !== '' && confirm.value !== password.value);
const canSubmit = computed(
    () =>
        !submitting.value &&
        username.value.trim() !== '' &&
        !usernameIssue.value &&
        policyProblems.value.length === 0 &&
        confirm.value === password.value,
);

watch(username, () => {
    usernameError.value = '';
});

const submit = async () => {
    if (!canSubmit.value) return;
    submitting.value = true;
    error.value = '';
    try {
        const res = await acceptInvite(props.code, username.value.trim(), password.value);
        authStore.setSession(res.user);
        await permissions.load(true);
        await navigateTo('/');
    } catch (e: unknown) {
        if (e instanceof InviteApiError) {
            if (e.code === 'USERNAME_TAKEN') {
                usernameError.value = 'This username is not available: pick another one.';
            } else if (isFinalInviteError(e.code)) {
                emit('finalError', inviteErrorState(e.code, e.status));
            } else if (e.status === 429) {
                error.value = 'Too many attempts: wait a minute and try again.';
            } else {
                error.value = e.message;
            }
        } else {
            error.value = 'The account could not be created. Try again.';
        }
    } finally {
        submitting.value = false;
    }
};

const inputClass =
    'bg-void/60 w-full rounded-[10px] border border-white/7 px-3.5 py-2.5 text-sm text-white ' +
    'outline-none transition-colors placeholder:text-white/20 focus:border-lava/35 ' +
    'disabled:cursor-not-allowed disabled:opacity-60 max-sm:py-3 max-sm:text-base';
</script>

<template>
    <form class="space-y-4" @submit.prevent="submit">
        <div class="flex flex-col gap-1.5">
            <label
                for="invite-username"
                class="text-dim text-[11px] font-medium tracking-wider uppercase"
            >
                Username
            </label>
            <input
                id="invite-username"
                v-model="username"
                type="text"
                :class="inputClass"
                :disabled="presetUsername || submitting"
                placeholder="Choose a username"
                autocomplete="username"
                autocapitalize="none"
                spellcheck="false"
                enterkeyhint="next"
            />
            <p v-if="presetUsername" class="text-dim text-[11px]">
                Chosen by the person who invited you. You can change it later in your settings.
            </p>
            <p v-else-if="usernameError || usernameIssue" class="text-lava text-[11px]">
                {{ usernameError || usernameIssue }}
            </p>
        </div>

        <div class="flex flex-col gap-1.5">
            <label
                for="invite-password"
                class="text-dim text-[11px] font-medium tracking-wider uppercase"
            >
                Password
            </label>
            <div class="relative">
                <input
                    id="invite-password"
                    v-model="password"
                    :type="showPassword ? 'text' : 'password'"
                    :class="[inputClass, 'pr-10']"
                    :disabled="submitting"
                    placeholder="Choose a password"
                    autocomplete="new-password"
                    enterkeyhint="next"
                />
                <button
                    type="button"
                    class="text-dim hover:text-muted absolute top-1/2 right-3 flex -translate-y-1/2
                        items-center transition-colors"
                    tabindex="-1"
                    :aria-label="showPassword ? 'Hide password' : 'Show password'"
                    @click="showPassword = !showPassword"
                >
                    <Icon
                        :name="
                            showPassword ? 'heroicons:eye-slash-16-solid' : 'heroicons:eye-16-solid'
                        "
                        class="h-4 w-4"
                    />
                </button>
            </div>
            <ul v-if="password" class="space-y-0.5 text-[11px]">
                <li
                    v-for="rule in policyProblems"
                    :key="rule"
                    class="text-dim flex items-center gap-1.5"
                >
                    <Icon name="heroicons:minus-small" class="h-3 w-3" />
                    {{ rule }}
                </li>
                <li
                    v-if="policyProblems.length === 0"
                    class="text-emerald flex items-center gap-1.5"
                >
                    <Icon name="heroicons:check" class="h-3 w-3" />
                    Strong enough
                </li>
            </ul>
            <p v-else class="text-dim text-[11px]">
                At least {{ preview.password_policy.min_length }} characters, with an uppercase
                letter, a lowercase letter and a digit.
            </p>
        </div>

        <div class="flex flex-col gap-1.5">
            <label
                for="invite-confirm"
                class="text-dim text-[11px] font-medium tracking-wider uppercase"
            >
                Confirm password
            </label>
            <input
                id="invite-confirm"
                v-model="confirm"
                :type="showPassword ? 'text' : 'password'"
                :class="inputClass"
                :disabled="submitting"
                placeholder="Type it again"
                autocomplete="new-password"
                enterkeyhint="go"
            />
            <p v-if="mismatch" class="text-lava text-[11px]">The passwords do not match.</p>
        </div>

        <div
            v-if="error"
            class="text-lava bg-lava/6 border-lava/12 flex items-start gap-2 rounded-[10px] border
                px-3 py-2.5 text-xs"
        >
            <Icon
                name="heroicons:exclamation-triangle-16-solid"
                class="mt-px h-3.5 w-3.5 shrink-0"
            />
            <span>{{ error }}</span>
        </div>

        <button
            type="submit"
            :disabled="!canSubmit"
            class="bg-lava hover:bg-lava-glow w-full rounded-[10px] px-4 py-3 text-sm font-semibold
                text-white transition-all disabled:cursor-not-allowed disabled:opacity-35"
        >
            <span v-if="submitting" class="flex items-center justify-center gap-2">
                <span
                    class="h-3.5 w-3.5 animate-spin rounded-full border-2 border-white/20
                        border-t-white"
                />
                Creating your account...
            </span>
            <span v-else>Create my account</span>
        </button>
    </form>
</template>
