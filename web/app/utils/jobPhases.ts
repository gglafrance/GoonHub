/** What each kind of job does, for the settings of the processing (names: useJobFormatting). */
export const JOB_PHASE_HINTS: Record<string, string> = {
    metadata: 'Duration, resolution and codecs.',
    thumbnail: 'Images of the videos and of the markers.',
    sprites: 'Images of the thumbnail strip and of the progress bar.',
    animated_thumbnails: 'Clips played on hover, and animated markers.',
    fingerprint: 'Compared to find the duplicates.',
    integrity: 'Finds the corrupt files. They are only read.',
    scan: 'Finds the new videos in the storage folders.',
};

const ORDER = Object.keys(JOB_PHASE_HINTS);

/** The steps in the order they usually run (the API has no fixed order). */
export const sortByPhase = <T extends { phase: string }>(list: T[]): T[] =>
    [...list].sort((a, b) => ORDER.indexOf(a.phase) - ORDER.indexOf(b.phase));
