# Themes and accent colors

Each account picks a color theme and an accent color (Settings > Browsingearance). An admin sets the
instance default, used by the accounts that did not pick their own and by the login page. The
default look is **Deep Space** with the **Lava** accent (`#ff4d4d`): the app looks exactly as it
did before themes existed.

## How it works

Every color of the app comes from CSS variables, the Tailwind tokens declared in
`web/app/assets/css/main.css` (`@theme`): `bg-void`, `text-lava`, `border-border`,
`bg-lava/10`... compile to `var(--color-...)`, and the hand-written CSS (video.js skin, scrubber,
gestures, login page) uses `var(--color-...)` and `color-mix(in srgb, var(--color-lava) 40%,
transparent)` for the translucent shades. The values in `main.css` are the Deep Space / Lava
ones.

A theme overrides them with an unlayered `:root{...}` sheet, `<style id="goonhub-theme">`, which
wins over the Tailwind theme layer:

1. **Before the first paint**: the inline script of `web/nuxt.config.ts` (`appearanceBootScript`)
   reads the last applied sheet from `localStorage` (`goonhub:appearance`) and adds it to the
   head while the page is parsed, before the app loads. `<html>` and `<body>` take
   `var(--color-void)` as background. No flash of the default colors on reload.
2. **At runtime**: the appearance store (`web/app/stores/appearance.ts`, started by
   `plugins/appearance.client.ts`) applies, by priority: the preview of Settings > Browsingearance
   while picking, the user's appearance from the settings (`settings.appearance`, resolved by the
   server), the instance default when signed out (`GET /api/v1/appearance`), and before any of
   those is known the cached appearance. It rewrites the sheet, updates the `theme-color` meta and
   caches the sheet for the next load (previews are not cached).
3. **Live updates**: `appearance:default` (broadcast when an admin changes the default) and
   `settings:appearance` (to the user's other tabs and devices when they save theirs) make the
   open tabs read `GET /api/v1/settings/appearance` again.

A theme change cross-fades the colors for 0.25 s (`html.theme-switching`), except when the
system asks for reduced motion (`prefers-reduced-motion: reduce`, checked in CSS and in the
store). Accent changes (the color picker moves continuously) are applied without transition. The
ambient glow of the watch page is unchanged: it follows the video colors and its own setting
(Settings > Player).

## Token list

Set by the **theme** (`THEMES` in `web/app/utils/themes.ts`):

| Token | Utility examples | Use |
|---|---|---|
| `--color-void` | `bg-void` | Page background, player background |
| `--color-surface` | `bg-surface` | Sidebars, inputs, glass panels (30 %) |
| `--color-panel` | `bg-panel` | Cards, popovers, glass cards (20 %) |
| `--color-elevated` | `bg-elevated` | Raised elements inside panels |
| `--color-fg` | `text-fg` | Body text |
| `--color-muted` | `text-muted` | Secondary text |
| `--color-dim` | `text-dim` | Tertiary text, hints |
| `--color-border` | `border-border` | Panel borders, dividers |
| `--color-border-hover` | `border-border-hover` | Hovered borders |

Set by the **accent** (`deriveAccent`):

| Token | Utility examples | Value |
|---|---|---|
| `--color-lava` | `text-lava`, `bg-lava`, `bg-lava/10`, `ring-lava` | The accent (lightened if too dark, see below) |
| `--color-lava-glow` | `hover:bg-lava-glow` | HSL lightness + 15/255 (hover, glows) |
| `--color-ember` | `from-ember` | HSL lightness - 16/255 (gradients, pressed) |
| `--color-on-lava` | `text-on-lava` | Text on solid accent fills: white, or `#0a0a0a` |

The shade steps are calibrated so that Lava gives exactly the Deep Space shades (`#ff6b6b`,
`#ff2d2d`). Not themed: `--color-emerald` (status, toggles), the status colors (`red-*`,
`amber-*`...), the marker and tag colors (user data), the white overlays (`bg-white/5`,
`border-white/10`, `text-white`).

### Contrast safeguards

- An accent with less than 3:1 contrast against the theme background (WCAG 1.4.11) is mixed
  with white until it reaches it; the picker says "Lightened to stay readable on this theme".
  None of the presets is changed on any theme (unit tested).
- Text on solid accent fills stays white while white reaches 3:1 on the accent (Lava gives
  3.3:1, as before), else it turns near black (Amber, Lime, Silver...). `main.css` applies
  `--color-on-lava` to the elements that combine a solid accent fill with `text-white`
  (`bg-lava`, `bg-lava-glow`, `bg-ember`, `bg-lava/80`, `bg-lava/90`, `hover:bg-lava`,
  `hover:bg-lava-glow`, `group-hover:bg-lava`); new code can use `text-on-lava` directly.

## Themes

| Id | Name | Notes |
|---|---|---|
| `deep-space` | Deep Space | The default, today's look |
| `oled` | OLED Black | Pure `#000` page and surfaces, panels just above black |
| `graphite` | Graphite | Lighter charcoal grays, slightly brighter secondary text |
| `ember` | Ember | Warm brown-black, cream text and borders |
| `contrast` | High Contrast | Black, pure white text, brighter secondary text, strong borders |

There is **no light theme**: the components use white overlays and white text directly
(`text-white`, `bg-white/5`, `border-white/10`, thousands of uses) on top of the tokens, so a
light theme would need every component reworked, not just new token values.

Accent presets (`ACCENT_PRESETS`): Lava `#ff4d4d`, Rose `#ff4d8d`, Orange `#ff7a33`, Amber
`#ffb020`, Lime `#a3e635`, Mint `#2dd4bf`, Sky `#38bdf8`, Blue `#5b7cff`, Violet `#a78bfa`, Silver
`#d4d4d8`. Any other color needs `appearance:custom_accent`.

## Adding a theme

1. Add an entry to `THEMES` in `web/app/utils/themes.ts`, with every token of `THEME_TOKENS`
   and the `id: '<id>', // theme` line on its own (the server test reads it).
2. Add the id to `AppearanceThemes` in `internal/core/appearance_catalog.go` (same order).
   `TestAppearanceCatalog_MatchesFrontend` checks that both lists match, so do the presets.
3. Run `bun test tests/themes.test.ts`: every token set, text contrast on the background, presets
   readable on the new background.

No migration: the theme id is a string column. A removed theme falls back to the instance
default (the server ignores unknown ids when it resolves an appearance).

## Adding colors to components

Use the tokens, never hex values: `text-lava`, `bg-lava/10`, `border-lava/30`, `bg-panel`,
`border-border`, `text-dim`. In `<style>` blocks use `var(--color-lava)` and
`color-mix(in srgb, var(--color-lava) 30%, transparent)` for a translucent shade; in a Tailwind
arbitrary value, `shadow-[0_0_8px_color-mix(in_srgb,var(--color-lava)_60%,transparent)]`. For
an inline style or an SVG fill, `'var(--color-lava)'` (in `:style`, not in an SVG presentation
attribute).

## Storage and API

- `user_settings.theme` (`''` = instance default) and `user_settings.accent_color`
  (`#rrggbb` lower case, `''` = instance default), migration 120. Saved with the other settings:
  `PATCH /api/v1/settings` (or `PUT`) with `theme` and `accent_color`. A value equal to the stored
  one is never refused.
- `GET /api/v1/settings` (and the `PUT`/`PATCH` answers) adds `appearance: {theme, accent_color,
  default_theme, default_accent_color}`: what the user gets (their choice when allowed and valid,
  else the default, theme and accent independently) and the instance default. Read-only, never
  sent back (`READ_ONLY_SETTINGS`).
- `GET /api/v1/settings/appearance`: the same object alone.
- `GET /api/v1/appearance` (public, the login page): `{theme, accent_color}`, the instance default.
- `PUT /api/v1/admin/appearance` (`appearance:manage_default`): `{theme, accent_color}`, both
  required; answers the stored default and broadcasts `appearance:default`.
- `instance_appearance`: one row (id 1), the instance default (`docs/DATABASE.md`, "Appearance").

## Permissions

| Permission | Gives | Default grant |
|---|---|---|
| `appearance:customize` | Choose one's own theme and a preset accent; resetting to the default is a change too | `user`, from `scenes:view` |
| `appearance:custom_accent` | Any accent color (color picker, hex code); needs `appearance:customize` too | `user`, from `scenes:view` |
| `appearance:manage_default` | Set the instance default (Settings > Browsingearance > Instance Default) | from `settings:manage` |

Without `appearance:customize` the user gets the instance default whatever is stored, the
Appearance tab only shows the Instance Default section (when they have
`appearance:manage_default`) or is hidden, and a change of `theme` or `accent_color` answers
`403`. A stored custom color without `appearance:custom_accent` falls back to the default
accent.
