import { createHash } from 'node:crypto';
import { createReadStream, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { Writable } from 'node:stream';
import { pipeline } from 'node:stream/promises';
import { createGunzip } from 'node:zlib';

const [imageRoot] = process.argv.slice(2);

function blobPath(digest) {
    if (!/^sha256:[0-9a-f]{64}$/.test(digest)) {
        throw new Error(`Invalid OCI digest ${digest}`);
    }
    return join(imageRoot, 'blobs', 'sha256', digest.slice(7));
}

function readDescriptor({ digest, size }) {
    const data = readFileSync(blobPath(digest));
    const actual = `sha256:${createHash('sha256').update(data).digest('hex')}`;
    if (data.length !== size || actual !== digest) {
        throw new Error(`OCI descriptor size or digest mismatch for ${digest}`);
    }
    return JSON.parse(data);
}

async function verifyLayer(layer, expectedDiffId) {
    const file = blobPath(layer.digest);
    if (statSync(file).size !== layer.size) {
        throw new Error('Layer size mismatch');
    }

    const compressedHash = createHash('sha256');
    const rawHash = createHash('sha256');
    await pipeline(
        createReadStream(file),
        async function* hashCompressed(source) {
            for await (const chunk of source) {
                compressedHash.update(chunk);
                yield chunk;
            }
        },
        createGunzip(),
        new Writable({
            write(chunk, _encoding, done) {
                rawHash.update(chunk);
                done();
            },
        }),
    );
    if (`sha256:${compressedHash.digest('hex')}` !== layer.digest) {
        throw new Error('Compressed layer digest mismatch');
    }
    if (`sha256:${rawHash.digest('hex')}` !== expectedDiffId) {
        throw new Error('Uncompressed layer digest (diff ID) mismatch');
    }
}

const { manifests } = JSON.parse(readFileSync(join(imageRoot, 'index.json'), 'utf8'));
const aliases = new Set(manifests.map((image) => image.annotations?.['org.opencontainers.image.ref.name']));
if (manifests.length !== 2 || !aliases.has('obsync') || !aliases.has('couchdb')) {
    throw new Error('Expected embedded obsync and couchdb images');
}

for (const image of manifests) {
    const alias = image.annotations['org.opencontainers.image.ref.name'];
    const { config, layers } = readDescriptor(image);
    const { architecture, os, rootfs } = readDescriptor(config);
    const diffIds = rootfs.diff_ids;
    if (os !== 'linux' || architecture !== 'amd64' || layers.length === 0 || layers.length !== diffIds.length) {
        throw new Error(`Unexpected image platform or layer count for ${alias}`);
    }
    for (const [index, layer] of layers.entries()) {
        try {
            await verifyLayer(layer, diffIds[index]);
        } catch (error) {
            throw new Error(`${alias} layer ${index + 1}: ${error.message}`, { cause: error });
        }
    }
    console.log(`Verified ${alias}: ${layers.length} embedded linux/amd64 layers`);
}
