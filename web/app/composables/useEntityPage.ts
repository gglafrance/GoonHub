import type { EntityDialog, EntityKind } from '~/types/entity';

/**
 * What the actor and studio pages have in common: the entity of the route, its scenes and
 * interactions, the actions the user may do and their dialogs.
 *
 * @param loadMore - Loaded with the scenes and the interactions
 */
export const useEntityPage = <
    T extends { id: number; uuid: string; name: string; aliases?: string[] },
>(
    kind: EntityKind,
    loadMore?: (entity: T) => Promise<void>,
) => {
    const route = useRoute();
    const router = useRouter();
    const api = useEntityApi(kind);
    const listPath = `/${kind}s`;

    const entity = ref<T | null>(null) as Ref<T | null>;
    const isLoading = ref(true);
    const error = ref<string | null>(null);
    const dialog = ref<EntityDialog | null>(null);

    const uuid = computed(() => route.params.uuid as string);
    const sceneList = useEntityScenes(kind, entity, uuid);
    const interactions = useEntityInteractions(kind, entity);

    // Create, edit and delete: actors:manage; merge: actors:merge; PornDB fetch: both
    // actors:manage and porndb:use (the same for the studios)
    const perms = useMyPermissions();
    const canManage = computed(() => perms.has(`${kind}s:manage`));
    const can = computed(() => ({
        create: canManage.value,
        fetch: canManage.value && perms.has('porndb:use'),
        edit: canManage.value,
        merge: perms.has(`${kind}s:merge`),
        delete: canManage.value,
    }));

    const load = async () => {
        try {
            isLoading.value = true;
            error.value = null;
            const loaded: T = await api.fetchByUUID(uuid.value);
            entity.value = loaded;
            await Promise.all([
                sceneList.load(sceneList.page.value),
                interactions.load(),
                loadMore?.(loaded),
            ]);
        } catch (err) {
            error.value = err instanceof Error ? err.message : `Failed to load ${kind}`;
        } finally {
            isLoading.value = false;
        }
    };

    onMounted(load);
    watch(uuid, load);

    // Back to the list with its filters, page and scroll position when coming from it
    const { backTo } = useNavOrigin();
    const goBack = () => backTo(listPath);

    const closeDialog = () => {
        dialog.value = null;
    };

    const onUpdated = () => {
        closeDialog();
        load();
    };

    /** After a creation or a merge: the page of the other entity. */
    const goToEntity = (target: string) => {
        closeDialog();
        router.push(`${listPath}/${target}`);
    };

    const onDeleted = () => {
        closeDialog();
        router.push(listPath);
    };

    const onAliasesUpdated = (aliases: string[]) => {
        if (entity.value) entity.value.aliases = aliases;
    };

    /** Saves the fields taken from ThePornDB. */
    const applyMetadata = async (data: Record<string, unknown>) => {
        if (!entity.value) return;
        try {
            await api.update(entity.value.id, data);
            closeDialog();
            await load();
        } catch (err) {
            error.value = err instanceof Error ? err.message : `Failed to update ${kind}`;
        }
    };

    return {
        entity,
        isLoading,
        error,
        sceneList,
        interactions,
        canManage,
        can,
        dialog,
        closeDialog,
        goBack,
        onUpdated,
        goToEntity,
        onDeleted,
        onAliasesUpdated,
        applyMetadata,
    };
};
