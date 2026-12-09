// Baut die Web-GUI nach web/dist (wird ins Go-Binary eingebettet).
import * as esbuild from 'esbuild';
import { mkdir, readFile, rm, writeFile, copyFile } from 'node:fs/promises';
import path from 'node:path';

const watch = process.argv.includes('--watch');
const outdir = 'dist';

await rm(outdir, { recursive: true, force: true });
await mkdir(`${outdir}/assets`, { recursive: true });

const writeIndex = async (result) => {
  const outputs = Object.keys(result.metafile.outputs);
  const js = outputs.find((f) => f.endsWith('.js'));
  const css = outputs.find((f) => f.endsWith('.css'));
  const tpl = await readFile('index.html', 'utf8');
  const html = tpl
    .replace('<!--CSS-->', css ? `<link rel="stylesheet" href="/${path.relative(outdir, css)}">` : '')
    .replace('<!--JS-->', `<script type="module" src="/${path.relative(outdir, js)}"></script>`);
  await writeFile(`${outdir}/index.html`, html);
  await copyFile('favicon.svg', `${outdir}/favicon.svg`);
};

const options = {
  entryPoints: ['src/main.jsx'],
  bundle: true,
  minify: !watch,
  sourcemap: watch,
  format: 'esm',
  target: ['es2022', 'safari16'],
  outdir: `${outdir}/assets`,
  entryNames: '[name]-[hash]',
  jsx: 'automatic',
  loader: { '.js': 'jsx' },
  metafile: true,
  define: { 'process.env.NODE_ENV': watch ? '"development"' : '"production"' },
  logLevel: 'info',
  plugins: [{
    name: 'index-html',
    setup(build) {
      build.onEnd(async (result) => {
        if (result.errors.length === 0) await writeIndex(result);
      });
    },
  }],
};

if (watch) {
  const ctx = await esbuild.context(options);
  await ctx.watch();
} else {
  await esbuild.build(options);
}
