// Runs the script of a single file component without a DOM (its template is not rendered): the
// `<script setup>` is compiled by Vue itself, and its variables are given to the test.
import { plugin } from 'bun';
import { compileScript, parse } from 'vue/compiler-sfc';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import type { SetupContext } from 'vue';
import { mountComposable } from './composable';

const appDir = fileURLToPath(new URL('../../app/', import.meta.url)).replaceAll('\\', '/');

plugin({
    name: 'vue-script-setup',
    setup(build) {
        build.onLoad({ filter: /\.vue$/ }, ({ path }) => {
            const { descriptor } = parse(readFileSync(path, 'utf8'), { filename: path });
            const { content } = compileScript(descriptor, { id: 'test' });
            return {
                contents: content
                    .replaceAll("'~/", `'${appDir}`)
                    .replaceAll('import.meta.client', 'true'),
                loader: 'ts',
            };
        });
    },
});

interface Component {
    setup: (props: object, context: Partial<SetupContext>) => unknown;
}

/** Mounts the script of `file` (from app/); `T` lists the variables the test reads. */
export async function mountScript<T>(
    file: string,
    options: { props?: object; provide?: Record<string | symbol, unknown> } = {},
): Promise<{ vm: T; unmount: () => void }> {
    const { default: component } = (await import(appDir + file)) as { default: Component };
    const { result, unmount } = mountComposable(
        () => component.setup(options.props ?? {}, { expose() {}, emit() {} }) as T,
        options.provide,
    );
    return { vm: result, unmount };
}
