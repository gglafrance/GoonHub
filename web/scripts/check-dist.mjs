// Checks the generated SPA (web/dist) before it is embedded in the binary: no text file may
// contain NUL bytes, and every HTML page must be complete. A generation in the Docker build
// sometimes writes a page twice at once and leaves it padded with NUL bytes (seen on index.html:
// the app then fails to start with "Cannot read properties of undefined (reading 'app')").
// Exit code 1 lists the broken files; the Dockerfile generates again.
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const root = process.argv[2] ?? 'dist';
const text = /\.(html|js|mjs|css|json|webmanifest|txt|svg|xml)$/i;
const broken = [];

function walk(dir) {
    for (const name of readdirSync(dir)) {
        const path = join(dir, name);
        if (statSync(path).isDirectory()) {
            walk(path);
            continue;
        }
        if (!text.test(name)) continue;
        const data = readFileSync(path);
        if (data.includes(0)) {
            broken.push(`${path}: NUL bytes`);
            continue;
        }
        if (/\.html$/i.test(name) && !data.toString('utf8').trimEnd().endsWith('</html>')) {
            broken.push(`${path}: incomplete HTML`);
        }
    }
}

walk(root);
if (broken.length) {
    console.error(`check-dist: ${broken.length} broken file(s):\n${broken.join('\n')}`);
    process.exit(1);
}
console.log('check-dist: ok');
