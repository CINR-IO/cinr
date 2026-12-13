// Builds the folder that Tizen Studio signs: dist/.
import {build} from 'esbuild';
import {cpSync, rmSync} from 'node:fs';

rmSync('dist', {recursive: true, force: true});
cpSync('app', 'dist', {recursive: true});
cpSync('src/styles.css', 'dist/main.css');
cpSync('../LICENSE', 'dist/LICENSE.txt');
await build({
  entryPoints: ['src/main.ts'],
  outfile: 'dist/main.js',
  bundle: true,
  format: 'iife',
  // Tizen 5.0 runs Chromium 63.
  target: 'chrome63',
  charset: 'utf8',
  legalComments: 'eof',
});
