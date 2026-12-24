/** An actor or a studio: their pages, dialogs and requests are the same. */
export type EntityKind = 'actor' | 'studio';

/** The dialog open on an actor or studio page. */
export type EntityDialog = 'create' | 'fetch' | 'edit' | 'merge' | 'delete';
