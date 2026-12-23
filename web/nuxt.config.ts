// https://nuxt.com/docs/api/configuration/nuxt-config
import tailwindcss from '@tailwindcss/vite';
import { version as viteVersion } from 'vite';
import { BOOT_REQUESTS_SCRIPT } from './app/utils/bootRequests';

// Applies the account's theme before the first paint (docs/THEMES.md): the appearance store caches
// the resolved theme variables in localStorage (key APPEARANCE_CACHE_KEY of utils/themes.ts), this
// inline script puts them in a <style id="goonhub-theme"> sheet while the head is parsed, before the
// app loads. Kept tiny and dependency free; any error leaves the built-in Deep Space colors.
const appearanceBootScript =
    "(function(){try{var a=JSON.parse(localStorage.getItem('goonhub:appearance')||'null');" +
    "if(!a||typeof a.css!=='string'||a.css.indexOf(':root{')!==0)return;" +
    "var s=document.createElement('style');s.id='goonhub-theme';s.textContent=a.css;" +
    'document.head.appendChild(s);}catch(e){}})();';

// JS chunks. Left alone, the bundler makes one chunk per set of pages sharing a module: hundreds of
// tiny files, slow to load over HTTP/1.1 (6 connections). The modules shared by many lazy chunks
// (pages, dialogs) are grouped by how many of them use each module, most shared first. A module is
// always used by at least as many chunks as the modules importing it, so a group only imports the
// ones before it: no import cycle between chunks, hence no change of the evaluation order (which
// `entriesAware` merging does not guarantee).
const vendorGroups = [
    {
        name: 'vue-vendor',
        test: /node_modules[\\/](?:vue|@vue|vue-router)[\\/]/,
        priority: 50,
    },
    { name: 'videojs', test: /node_modules[\\/](?:video\.js|@videojs)[\\/]/, priority: 50 },
];
const chunkGroups = [
    ...vendorGroups,
    // Everything the app needs to start, in one file
    { name: 'entry', tags: ['$initial' as const], priority: 40 },
    // The icon component and its bundled drawings
    {
        name: 'icons',
        test: /[\\/](?:@nuxt[\\/]icon|@iconify)[\\/]|nuxt-icon-client-bundle/,
        priority: 38,
    },
    // Popups of the header, loaded once the page is shown
    { name: 'header', test: /[\\/]components[\\/]header[\\/]\w+Popup\.vue/, priority: 35 },
    { name: 'core', minShareCount: 15, priority: 30 },
    { name: 'common', minShareCount: 7, priority: 20 },
    { name: 'shared', minShareCount: 4, priority: 10 },
];
// Chunks nearly every page needs, which the entry does not import itself: every HTML page
// preloads them with the entry, instead of one round trip after it ran.
const preloadedChunks = ['icons', 'core', 'common', 'shared'];

// The groups need the bundler of Vite 8 (Rolldown). Vite 7 (Rollup), which package-lock.json still
// installs, only gets Vue and the player in chunks of their own.
const hasChunkGroups = Number.parseInt(viteVersion, 10) >= 8;

function vendorChunk(id: string): string | undefined {
    return vendorGroups.find((group) => group.test.test(id))?.name;
}

interface ChunkOptions {
    rollupOptions?: { output: { manualChunks: (id: string) => string | undefined } };
    rolldownOptions?: { output: { codeSplitting: { groups: typeof chunkGroups } } };
}

const chunkOptions: ChunkOptions = hasChunkGroups
    ? { rolldownOptions: { output: { codeSplitting: { groups: chunkGroups } } } }
    : { rollupOptions: { output: { manualChunks: vendorChunk } } };

export default defineNuxtConfig({
    compatibilityDate: '2025-07-15',
    devtools: { enabled: true },

    app: {
        head: {
            title: 'GoonHub',
            // viewport-fit=cover: the notch and home indicator insets are exposed through
            // env(safe-area-inset-*) (header, mobile tab bar)
            viewport: 'width=device-width, initial-scale=1, viewport-fit=cover',
            titleTemplate: '%s - GoonHub',
            // The theme's page background once the theme sheet is in (see appearanceBootScript)
            htmlAttrs: {
                style: 'background-color:var(--color-void,#050505)',
            },
            bodyAttrs: {
                style: 'background-color:var(--color-void,#050505)',
            },
            script: [
                { innerHTML: appearanceBootScript, tagPosition: 'head' },
                { innerHTML: BOOT_REQUESTS_SCRIPT, tagPosition: 'head' },
            ],
            link: [
                { rel: 'preconnect', href: 'https://fonts.googleapis.com' },
                {
                    rel: 'preconnect',
                    href: 'https://fonts.gstatic.com',
                    crossorigin: '',
                },
                {
                    rel: 'stylesheet',
                    href: 'https://fonts.googleapis.com/css2?family=JetBrains+Mono:wght@400;500;600&family=Outfit:wght@400;500;600;700&display=swap',
                },
                { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' },
                { rel: 'icon', type: 'image/x-icon', href: '/favicon.ico' },
                { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' },
                { rel: 'manifest', href: '/manifest.webmanifest' },
            ],
            meta: [
                { name: 'description', content: 'GoonHub - Your personal video library' },
                { property: 'og:site_name', content: 'GoonHub' },
                { property: 'og:type', content: 'website' },
                { name: 'theme-color', content: '#050505' },
                { name: 'mobile-web-app-capable', content: 'yes' },
                { name: 'apple-mobile-web-app-capable', content: 'yes' },
                { name: 'apple-mobile-web-app-status-bar-style', content: 'black-translucent' },
                { name: 'apple-mobile-web-app-title', content: 'GoonHub' },
            ],
        },
    },

    vue: {
        compilerOptions: {
            isCustomElement: (tag) => tag.startsWith('media-'),
        },
    },

    modules: [
        '@nuxt/eslint',
        '@pinia/nuxt',
        '@nuxt/icon',
        '@pinia-plugin-persistedstate/nuxt',
        '@vite-pwa/nuxt',
    ],

    pwa: {
        registerType: 'autoUpdate',
        manifest: {
            name: 'GoonHub',
            short_name: 'GoonHub',
            description: 'Your personal video library',
            theme_color: '#050505',
            background_color: '#050505',
            display: 'standalone',
            orientation: 'portrait',
            icons: [
                { src: 'pwa-192x192.png', sizes: '192x192', type: 'image/png' },
                { src: 'pwa-512x512.png', sizes: '512x512', type: 'image/png' },
                {
                    src: 'pwa-maskable-192x192.png',
                    sizes: '192x192',
                    type: 'image/png',
                    purpose: 'maskable',
                },
                {
                    src: 'pwa-maskable-512x512.png',
                    sizes: '512x512',
                    type: 'image/png',
                    purpose: 'maskable',
                },
            ],
            screenshots: [
                {
                    src: 'screenshot-wide.png',
                    sizes: '1280x720',
                    type: 'image/png',
                    form_factor: 'wide',
                },
                {
                    src: 'screenshot-narrow.png',
                    sizes: '750x1334',
                    type: 'image/png',
                    form_factor: 'narrow',
                },
            ],
        },
        workbox: {
            navigateFallback: '/',
            globPatterns: ['**/*.{js,css,html,png,svg,ico,woff2}'],
            runtimeCaching: [
                {
                    urlPattern: /^\/api\/.*/i,
                    handler: 'NetworkFirst',
                    options: {
                        cacheName: 'api-cache',
                        expiration: { maxAgeSeconds: 60 * 5 },
                    },
                },
                {
                    urlPattern:
                        /^\/(thumbnails|sprites|actor-images|studio-logos|marker-thumbnails|scene-previews|emotes)\/.*/i,
                    handler: 'CacheFirst',
                    options: {
                        cacheName: 'media-cache',
                        expiration: { maxEntries: 500, maxAgeSeconds: 60 * 60 * 24 * 30 },
                    },
                },
            ],
        },
        devOptions: {
            enabled: true,
            type: 'module',
        },
    },

    icon: {
        clientBundle: {
            scan: true,
            // Icons of the settings sections (utils/settingsTabs.ts) and others the template
            // scanner cannot discover.
            icons: [
                'heroicons:swatch',
                'heroicons:computer-desktop',
                'heroicons:puzzle-piece',
                'heroicons:wrench-screwdriver',
                'heroicons:inbox-stack',
                'heroicons:user-circle',
                'heroicons:lock-closed',
                'heroicons:squares-2x2',
                'heroicons:home',
                'heroicons:bars-3',
                'heroicons:funnel',
                'heroicons:adjustments-horizontal',
                'heroicons:folder',
                'heroicons:tag',
                'heroicons:queue-list',
                'heroicons:cpu-chip',
                'heroicons:megaphone',
                'heroicons:arrow-down-tray',
                // Channels of the TV (utils/tv.ts TV_CHANNEL_ICONS)
                'heroicons:tv',
                'heroicons:film',
                'heroicons:play-circle',
                'heroicons:device-phone-mobile',
                'heroicons:clock',
                'heroicons:moon',
                'heroicons:sun',
                'heroicons:sparkles',
                'heroicons:bolt',
                'heroicons:fire',
                'heroicons:heart',
                'heroicons:star',
                'heroicons:musical-note',
                'heroicons:camera',
                'heroicons:users',
                'heroicons:trophy',
            ],
        },
    },

    css: ['./app/assets/css/main.css'],

    ssr: false,

    pinia: {
        storesDirs: ['./stores/**'],
    },

    nitro: {
        output: {
            publicDir: 'dist',
        },
    },

    vite: {
        plugins: [tailwindcss()],
        build: { ...chunkOptions },
        server: {
            proxy: {
                '/api': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                    // Goon2gether WebSocket (/api/v1/together/lobbies/:id/ws)
                    ws: true,
                },
                '/thumbnails': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                },
                '/sprites': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                },
                '/vtt': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                },
                '/actor-images': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                },
                '/studio-logos': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                },
                '/marker-thumbnails': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                },
                '/scene-previews': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                },
                '/emotes': {
                    target: 'http://localhost:8080',
                    changeOrigin: true,
                },
            },
        },
    },

    hooks: {
        'build:manifest'(manifest) {
            if (!hasChunkGroups) return;
            const chunks = Object.entries(manifest);
            const entry = chunks.find(([, chunk]) => chunk.isEntry)?.[1];
            if (!entry) return;
            const preloaded = chunks.filter(([, c]) => preloadedChunks.includes(c.name ?? ''));
            entry.imports = [...(entry.imports ?? []), ...preloaded.map(([key]) => key)];
        },
    },

    imports: {
        dirs: [
            // Scan all subdirectories of composables/
            'composables/**',
        ],
    },
});
