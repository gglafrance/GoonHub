# Settings pages

`/settings` is one sidebar (17 sections at most for an admin, meant to fit on a screen), the pages of the section as tabs, and one save bar for all of them.

## Structure

- `web/app/utils/settingsTabs.ts`: `SETTINGS_SECTIONS`, the sections (sidebar) in two groups, **You** (the account) and **Server**, and their pages (tabs) with the permissions of each. A section without a page the user may open is hidden.
- `web/app/pages/settings.vue`: the shell. `components/settings/shell/`: `Nav` (search and sections), `Tabs`, `Panel` (page key to component), `SaveBar`, `LeaveModal`.
- A page is addressed by `?tab=&subtab=` (`&scope=instance` when the tab exists for the account and for the server, like the appearance). Other pages link to them: keep them stable when a page moves to another section.
- On phones `/settings` is the list of the sections; a page takes the whole screen with a link back.

To add a page: an entry in `SETTINGS_SECTIONS`, a line in `shell/Panel.vue`, its settings in `SETTINGS_INDEX`. A new section icon also goes into `icon.clientBundle.icons` of `nuxt.config.ts` (the scanner does not see the icons of `.ts` files).

## Components

A page is a `<div class="space-y-9">` of `SettingsSection` (title, description, `#actions`), each a panel of rows. `plain` drops the panel for tables and boards. The rows:

| Component | For |
| --- | --- |
| `SettingsSwitch` | on or off |
| `SettingsChoice` | up to four short options (segmented control); options with `desc` become cards |
| `SettingsSelect` | more options |
| `SettingsNumber` | a number: `min`, `max`, `unit`, `nullable`. Out of bounds, the field turns red and saving waits |
| `SettingsRange` | a number on a slider |
| `SettingsText` | a text |
| `SettingsRow` | anything else (`stack`: control under the label) |

`SettingsNotice` (success, error, warning, info) and `SettingsLoading` complete them. Raw controls use the utilities `settings-input`, `settings-select`, `settings-button`, `settings-button-primary`, `settings-button-danger` and `settings-panel` of `assets/css/main.css`.

Text: labels 14px, hints 13px, nothing under 12px. Sentence case. No title repeating the name of the page. A hint says what changes for the user, in one or two short sentences, and is left out when the label is enough.

## Saving

There is no Save button inside a page. Settings are edited in a draft and the save bar appears at the bottom when something changed (Ctrl+S saves too, leaving asks first):

- settings of the account: `useDraftSetting('key', fallback)`, a ref on the draft of the settings store;
- an object loaded from the server and sent back whole: `useSettingsObject({ load, save, afterSave })`, which returns `form` and `loadError`;
- anything else: `useSettingsForm({ dirty, save, discard, invalid })`. `save` must throw when it fails.

Buttons inside a page are for actions (scan, test, create, delete), which apply at once.

## Search

The search finds pages and the settings inside them, in the sidebar and in the command palette (`utils/settingsSearch.ts`). The rows carry an anchor made from their label (`data-setting`); `&setting=<anchor>` in the URL scrolls to the row and highlights it. `SETTINGS_INDEX` lists the labels of each page, with other words when useful; a test fails when a label no longer exists in the components.
