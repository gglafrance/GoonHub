import auth from '~/middleware/auth';

/**
 * Registers the auth middleware, used by nearly every page, from the entry file. Left to the page
 * meta alone it is a file of its own, requested once the entry has run: one more round trip
 * before anything renders.
 */
export default defineNuxtPlugin(() => {
    addRouteMiddleware('auth', auth);
});
