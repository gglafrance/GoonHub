import type { PmvPlayer } from '~/composables/usePmvPlayer';

/**
 * Keys of the PMV player: space plays, the arrows move by 5 seconds, M mutes. `extra` adds
 * those of the page, by key ("f", "Delete", "ctrl+z"...). Ignored in a text field.
 */
export const usePmvShortcuts = (player: PmvPlayer, extra: Record<string, () => unknown> = {}) => {
    const keys: Record<string, () => unknown> = {
        ' ': () => player.toggle(),
        ArrowLeft: () => player.seek(player.time.value - 5),
        ArrowRight: () => player.seek(player.time.value + 5),
        m: () => (player.muted.value = !player.muted.value),
        ...extra,
    };
    const onKey = (e: KeyboardEvent) => {
        const target = e.target as HTMLElement | null;
        const typing = target?.closest('input:not([type=range]), textarea, select, [role=dialog]');
        if (typing || e.defaultPrevented || e.altKey) return;
        const name = e.key.length === 1 ? e.key.toLowerCase() : e.key;
        const combo = `${e.ctrlKey || e.metaKey ? 'ctrl+' : ''}${e.shiftKey ? 'shift+' : ''}${name}`;
        const action = keys[combo];
        if (!action) return;
        // Space on a focused button would press it too
        e.preventDefault();
        if (e.key === ' ') target?.blur?.();
        action();
    };
    onMounted(() => window.addEventListener('keydown', onKey));
    onBeforeUnmount(() => window.removeEventListener('keydown', onKey));
};
