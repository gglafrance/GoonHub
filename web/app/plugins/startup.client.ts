import auth from '~/middleware/auth';

export default defineNuxtPlugin(() => {
    // The auth middleware, used by nearly every page, is part of the entry file. Left to the page
    // meta alone it is a file of its own, requested once the entry has run: one more round trip
    // before anything renders.
    addRouteMiddleware('auth', auth);

    // Stores with watchers that pages create: Vue ties a watcher to the component being set up,
    // so the first page using them stayed in memory (its elements too) for as long as the store.
    useCardProgressStore();
    useSearchStore();
});
