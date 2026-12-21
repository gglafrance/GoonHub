/** Whether the system asks for less motion, kept up to date. False until mounted. */
export function useReducedMotion() {
    const reduced = ref(false);
    let mql: MediaQueryList | null = null;
    const update = () => (reduced.value = !!mql?.matches);

    onMounted(() => {
        mql = window.matchMedia('(prefers-reduced-motion: reduce)');
        update();
        mql.addEventListener('change', update);
    });
    onBeforeUnmount(() => mql?.removeEventListener('change', update));

    return reduced;
}
