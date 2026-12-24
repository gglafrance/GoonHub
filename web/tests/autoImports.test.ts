import { describe, expect, test } from 'bun:test';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

// Nuxt auto-imports what these folders export. When two files export the same name, it keeps
// only one of them, with a mere warning: the callers of the other one silently get it instead.
const app = join(import.meta.dir, '../app');

describe('auto-imported names', () => {
    test('are exported by one file only', () => {
        const files = new Map<string, string[]>();
        for (const folder of ['composables', 'utils', 'stores']) {
            for (const file of readdirSync(join(app, folder), { withFileTypes: true })) {
                if (!file.isFile() || !file.name.endsWith('.ts')) continue;
                const source = readFileSync(join(app, folder, file.name), 'utf8');
                const names = source.matchAll(
                    /^export (?:async )?(?:function\*?|const|let|class|enum) ([\w$]+)/gm,
                );
                for (const name of new Set(Array.from(names, (m) => m[1]!))) {
                    files.set(name, [...(files.get(name) ?? []), `${folder}/${file.name}`]);
                }
            }
        }
        expect(files.size).toBeGreaterThan(500);
        expect([...files].filter(([, from]) => from.length > 1)).toEqual([]);
    });
});
