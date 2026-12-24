import { describe, expect, test } from 'bun:test';
import { Glob } from 'bun';
import { SETTINGS_INDEX, searchSettings, settingAnchor } from '../app/utils/settingsSearch';
import {
    SETTINGS_SECTIONS,
    settingsPageKey,
    visibleSettingsSections,
} from '../app/utils/settingsTabs';

const sections = visibleSettingsSections(() => true);
const top = (query: string) => {
    const m = searchSettings(sections, query)[0];
    return m && (m.setting || m.page.label);
};

describe('settings index', () => {
    test('every key is a page and every anchor is unique in its page', () => {
        const keys = new Set(SETTINGS_SECTIONS.flatMap((s) => s.pages.map(settingsPageKey)));
        for (const [key, labels] of Object.entries(SETTINGS_INDEX)) {
            expect(keys.has(key)).toBe(true);
            const anchors = labels.map((l) => settingAnchor(l.split('|')[0]!));
            expect(new Set(anchors).size).toBe(anchors.length);
        }
    });

    test('every label exists in a settings component', async () => {
        const root = `${import.meta.dir}/../app/`;
        const dirs = ['components/settings', 'components/duplicates', 'components/tv', 'utils'];
        let source = '';
        for (const dir of dirs) {
            for await (const file of new Glob('**/*.{vue,ts}').scan(root + dir)) {
                if (!file.endsWith('settingsSearch.ts')) {
                    source += await Bun.file(`${root}${dir}/${file}`).text();
                }
            }
        }
        const missing = Object.values(SETTINGS_INDEX)
            .flat()
            .map((l) => l.split('|')[0]!)
            .filter((l) => !source.includes(l) && !source.includes(l.replaceAll("'", "\\'")));
        expect(missing).toEqual([]);
    });
});

describe('searchSettings', () => {
    test('finds a setting by its label, whatever the case and the accents', () => {
        expect(top('autoplay')).toBe('Autoplay');
        expect(top('AUTOPLÂY')).toBe('Autoplay');
        expect(searchSettings(sections, 'autoplay')[0]!.to).toBe(
            '/settings?tab=player&setting=autoplay',
        );
    });

    test('finds a page by its older name', () => {
        expect(top('dlq')).toBe('Dead letters');
        expect(top('meilisearch')).toBe('Search');
    });

    test('every word must match', () => {
        expect(searchSettings(sections, 'autoplay torrents')).toEqual([]);
        expect(searchSettings(sections, '  ')).toEqual([]);
    });

    test('only searches what the user can open', () => {
        const own = visibleSettingsSections(() => false);
        expect(searchSettings(own, 'storage')).toEqual([]);
    });
});
