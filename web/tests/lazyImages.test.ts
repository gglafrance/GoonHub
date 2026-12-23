import { readFileSync } from 'node:fs';
import { Glob } from 'bun';
import { expect, test } from 'bun:test';

// Vue sets the attributes in the order of the template. An image already in the memory cache
// starts loading as soon as it has its src: with loading="lazy" set after it, all the images of a
// list visited before load at once, even far below the screen.
test('loading="lazy" comes before the src of the images', () => {
    const wrong: string[] = [];
    const app = new URL('../app', import.meta.url).pathname.replace(/^\/([A-Za-z]:)/, '$1');
    for (const file of new Glob('**/*.vue').scanSync(app)) {
        const text = readFileSync(`${app}/${file}`, 'utf8');
        for (const [tag] of text.matchAll(/<img\b(?:"[^"]*"|[^">])*>/g)) {
            const loading = tag.search(/\s:?loading="/);
            const src = tag.search(/\s:?src="/);
            if (loading > src && src >= 0) wrong.push(file);
        }
    }
    expect(wrong).toEqual([]);
});
