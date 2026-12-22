import type { InjectionKey, Ref } from 'vue';

/**
 * One way to save on every settings page: a panel declares its form, the settings page shows
 * the save bar as soon as something changed (Ctrl+S saves too) and asks before leaving.
 */
export interface SettingsForm {
    dirty: () => boolean;
    /** Must throw when it fails: the message is shown in the save bar. */
    save: () => Promise<unknown>;
    discard: () => void;
    /** Why the form cannot be saved as it is ('' when it can). */
    invalid?: () => string;
    /** Survives a change of page (the draft of the account's settings). */
    keep?: boolean;
}

interface SettingsForms {
    register: (form: SettingsForm) => () => void;
    /** A field whose value is out of bounds, until the returned function is called. */
    registerInvalid: (invalid: () => string) => () => void;
}

const KEY: InjectionKey<SettingsForms> = Symbol('settings-forms');
const SAVED_MS = 2500;

/** Settings page side. */
export function provideSettingsForms() {
    const forms = shallowReactive(new Set<SettingsForm>());
    const fields = shallowReactive(new Set<() => string>());
    const saving = ref(false);
    const saved = ref(false);
    const error = ref('');
    let timer: ReturnType<typeof setTimeout> | undefined;

    const register = (form: SettingsForm) => {
        forms.add(form);
        return () => forms.delete(form);
    };
    provide(KEY, {
        register,
        registerInvalid(invalid) {
            fields.add(invalid);
            return () => fields.delete(invalid);
        },
    });

    const pending = computed(() => [...forms].filter((f) => f.dirty()));
    const dirty = computed(() => pending.value.length > 0);
    /** Changes lost when another page of the settings opens. */
    const dirtyHere = computed(() => pending.value.some((f) => !f.keep));
    const invalid = computed(
        () =>
            pending.value.map((f) => f.invalid?.() ?? '').find(Boolean) ||
            (dirty.value && [...fields].map((f) => f()).find(Boolean)) ||
            '',
    );

    watch(dirty, (now) => {
        if (now) saved.value = false;
        else error.value = '';
    });

    /** False when nothing could be saved. */
    async function save(): Promise<boolean> {
        if (saving.value || invalid.value) return false;
        saving.value = true;
        error.value = '';
        try {
            for (const form of pending.value) await form.save();
            saved.value = true;
            clearTimeout(timer);
            timer = setTimeout(() => (saved.value = false), SAVED_MS);
            return true;
        } catch (e: unknown) {
            error.value = e instanceof Error ? e.message : 'The changes could not be saved';
            return false;
        } finally {
            saving.value = false;
        }
    }

    function discard(onlyHere = false) {
        error.value = '';
        for (const form of pending.value) if (!onlyHere || !form.keep) form.discard();
    }

    onScopeDispose(() => clearTimeout(timer));
    return { register, dirty, dirtyHere, invalid, saving, saved, error, save, discard };
}

/** Panel side: declares a form for as long as the component lives. */
export function useSettingsForm(form: SettingsForm) {
    const unregister = inject(KEY, null)?.register(form);
    if (unregister) onScopeDispose(unregister);
}

/** Field side: blocks the save while the value is not valid. */
export function useSettingsFieldCheck(invalid: () => string) {
    const unregister = inject(KEY, null)?.registerInvalid(invalid);
    if (unregister) onScopeDispose(unregister);
}

/**
 * The usual form of a panel: an object loaded from the server, edited in place and sent back
 * whole. `save` returns what the server stored.
 */
export function useSettingsObject<T extends object>(options: {
    load: () => Promise<T>;
    save: (value: T) => Promise<T>;
    afterSave?: () => unknown;
    invalid?: (value: T) => string;
}) {
    const form = ref<T | null>(null) as Ref<T | null>;
    const original = ref('');
    const loadError = ref('');

    const copy = (value: T): T => JSON.parse(JSON.stringify(value));
    function adopt(value: T) {
        form.value = copy(value);
        original.value = JSON.stringify(form.value);
    }
    const dirty = computed(() => !!form.value && JSON.stringify(form.value) !== original.value);

    async function reload() {
        loadError.value = '';
        try {
            adopt(await options.load());
        } catch (e: unknown) {
            loadError.value = e instanceof Error ? e.message : 'The settings could not be loaded';
        }
    }

    useSettingsForm({
        dirty: () => dirty.value,
        save: async () => {
            if (!form.value) return;
            adopt(await options.save(copy(form.value)));
            void options.afterSave?.();
        },
        discard: () => {
            if (original.value) form.value = JSON.parse(original.value);
        },
        invalid: () => (form.value && options.invalid?.(form.value)) || '',
    });
    onMounted(reload);

    return { form, dirty, loadError, reload, adopt };
}
