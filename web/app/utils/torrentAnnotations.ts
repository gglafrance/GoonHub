// Badges of the torrent files and of the Add dialog (annotations come from the server: the
// inspect annotators registered by the features, docs/TORRENTS.md).
import type { TorrentAnnotation, TorrentAnnotationTone } from '~/types/torrents';

/** Theme token classes of a badge tone. */
export function annotationToneClasses(tone: TorrentAnnotationTone | string): string {
    switch (tone) {
        case 'success':
            return 'border-emerald/30 bg-emerald/10 text-emerald';
        case 'warning':
            return 'border-amber-500/30 bg-amber-500/10 text-amber-400';
        case 'danger':
            return 'border-lava/40 bg-lava/10 text-lava';
        default:
            return 'border-border bg-white/5 text-muted';
    }
}

/** File indexes some annotation suggests not downloading. */
export function deselectedByAnnotations(
    files: Record<number, TorrentAnnotation[]> | undefined,
): Set<number> {
    const out = new Set<number>();
    for (const [index, notes] of Object.entries(files ?? {})) {
        if (notes.some((n) => n.deselect)) out.add(Number(index));
    }
    return out;
}
