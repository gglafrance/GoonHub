/**
 * Applies the theme and accent color (docs/THEMES.md) and keeps them up to date: the appearance
 * store watches the settings, the instance default and the live events.
 */
export default defineNuxtPlugin(() => {
    useAppearanceStore().start();
});
