import { cpSync, readFileSync, realpathSync, symlinkSync, writeFileSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';

const [installedEntry, destination] = process.argv.slice(2);
const cliRoot = resolve(dirname(realpathSync(installedEntry)), '..');
const packer = 'lib/app/lpk_build_images_pack_local.js';
const source = readFileSync(join(cliRoot, packer), 'utf8');
const streamImport = "import { Transform } from 'node:stream';";
const layerProbe = 'await probeEntry(entry, 2)';

if (!source.includes(streamImport) || !source.includes(layerProbe)) {
    throw new Error('Unrecognized lzc-cli 2.0.9 image packer');
}

for (const entry of ['package.json', 'lib', 'scripts']) {
    cpSync(join(cliRoot, entry), join(destination, entry), { recursive: true });
}
symlinkSync(join(cliRoot, 'node_modules'), join(destination, 'node_modules'), 'dir');

// Minipass can signal done with the final tar chunk still in value.
// Use Node's readable iterator to preserve the whole layer under backpressure.
writeFileSync(join(destination, packer), source
    .replace(streamImport, "import { PassThrough, Transform } from 'node:stream';")
    .replace(layerProbe, 'await probeEntry(entry.pipe(new PassThrough()), 2)'));

console.log(join(destination, 'scripts', 'cli.js'));
