import type { PmvCut } from '~/types/pmv';

/** An original video of a PMV, with the excerpts taken from it, in the order they are shown. */
export interface PmvSourceVideo {
    sceneId: number;
    cuts: PmvCut[];
    /** Seconds of the PMV that show it */
    shown: number;
}

/** The original videos of an edit, in the order they first appear (docs/PMV.md "Originals"). */
export const pmvSourceVideos = (cuts: PmvCut[]): PmvSourceVideo[] => {
    const byScene = new Map<number, PmvSourceVideo>();
    for (const cut of [...cuts].sort((a, b) => a.start - b.start)) {
        let video = byScene.get(cut.scene_id);
        if (!video) {
            video = { sceneId: cut.scene_id, cuts: [], shown: 0 };
            byScene.set(cut.scene_id, video);
        }
        video.cuts.push(cut);
        video.shown += cut.end - cut.start;
    }
    return [...byScene.values()];
};

/** Watch page of the original, at the moment the excerpt starts. */
export const pmvOriginalPath = (cut: Pick<PmvCut, 'scene_id' | 'src_in'>): string =>
    `/watch/${cut.scene_id}?t=${Math.floor(cut.src_in)}`;
