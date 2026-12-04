#!/usr/bin/env python3
"""Separate original upstream archives from the rehostable Windows runtime.

This producer never publishes anything. It verifies byte-identical original
package files before omitting them from the base archive. The desktop assembles
those files privately from the original publishers, without package scripts.
"""
import hashlib
import json
from pathlib import Path, PurePosixPath
import re
import zipfile

from native_distribution import sha
from native_package_info import info_files, payload_size

ORIGINAL_PACKAGES = ('git', 'ucrt', 'vc14_runtime', 'vcomp14')


def relative(value):
    path = PurePosixPath(value.replace('\\', '/'))
    if not path.parts or path.is_absolute() or '..' in path.parts or ':' in str(path) or '\x00' in str(path):
        raise ValueError('Unsafe original package path')
    return path.as_posix()


def component_identity(component):
    parts = component.get('upstream', [])
    if not parts:
        return component['sha256']
    fields = [component['sha256'], str(component['downloadBytes']), str(component['unpackedBytes'])]
    for part in parts:
        fields += [part['format'], part['prefix'], part['sha256'], str(part['downloadBytes']), str(part['unpackedBytes'])]
    return hashlib.sha256(('\0'.join(fields) + '\0').encode()).hexdigest()


def curate(bundle, archives, dtc_archive, dtc_url, dtc_sha256, library=None):
    runtime = bundle / 'runtime'
    manifest = bundle / 'provenance/runtime-upstreams.json'
    if manifest.exists():
        raise ValueError('Runtime was already curated')
    records = {}
    for file in (runtime / 'conda-meta').glob('*.json'):
        record = json.loads(file.read_text(encoding='utf-8'))
        records[record['name']] = (file, record)
    parts, remove, producer_only = [], set(), []
    for name in [*ORIGINAL_PACKAGES, '7za']:
        metadata_file, record = records[name]
        url, expected, archive = archives[name]
        if sha(archive) != expected or record['url'] != url or record.get('sha256') != expected:
            raise ValueError('Original runtime package pin differs from the producer lock: ' + name)
        index, info = info_files(archive, library)
        if index['name'] != name or str(index['version']) != record['version'] or index['build'] != record['build']:
            raise ValueError('Original package does not match packed runtime metadata')
        paths = json.loads(info['info/paths.json'])['paths'] if 'info/paths.json' in info else []
        by_name = {relative(p['_path']): p for p in paths}
        for value in record['files']:
            value = relative(value)
            file = runtime / value
            if not file.is_file() or file.is_symlink():
                raise ValueError('Missing/unsupported original runtime file: ' + value)
            original = by_name.get(value)
            if original and original.get('sha256') and sha(file) != original['sha256']:
                raise ValueError('Packed file differs from the original archive: ' + value)
            remove.add(file)
        if name == '7za':
            # Used only to assemble the SDK on the producer. Go installs the
            # consumer's archives; no 7-Zip executable is needed there.
            remove.add(metadata_file)
            producer_only.append(name)
            continue
        if not paths:
            raise ValueError('Original package lacks a bounded file inventory')
        unpacked = payload_size(archive, library)
        unpacked += sum(len(data) for p, data in info.items() if p.startswith('info/licenses/'))
        parts.append(dict(format='conda', url=url, sha256=expected, downloadBytes=archive.stat().st_size,
                          unpackedBytes=unpacked, prefix='runtime'))
    if sha(dtc_archive) != dtc_sha256:
        raise ValueError('Original DTC ZIP differs from its pinned publisher archive')
    with zipfile.ZipFile(dtc_archive) as archive:
        dtc_bytes = sum(m.file_size for m in archive.infolist() if not m.is_dir())
    dtc = runtime / 'Tools/dtc'
    if not dtc.is_dir():
        dtc = runtime / 'tools/dtc'
    if not dtc.is_dir():
        raise ValueError('Packed runtime has no original DTC tree')
    with zipfile.ZipFile(dtc_archive) as archive:
        for member in archive.infolist():
            if not member.is_dir():
                file = dtc / relative(member.filename)
                if not file.is_file() or file.is_symlink() or sha(file) != hashlib.sha256(archive.read(member)).hexdigest():
                    raise ValueError("Packed DTC file differs from the original publisher archive")
    dtc_parts = list(dtc.rglob('*'))
    if any(p.is_symlink() for p in dtc_parts):
        raise ValueError('Unsupported DTC tree links')
    remove.update(p for p in dtc_parts if p.is_file())
    parts.append(dict(format='zip', url=dtc_url, sha256=dtc_sha256, downloadBytes=dtc_archive.stat().st_size,
                      unpackedBytes=dtc_bytes, prefix='runtime/Tools/dtc'))
    # All input checks finish before altering the owned producer copy.
    for file in remove:
        file.unlink()
    for folder in sorted([p for p in runtime.rglob('*') if p.is_dir()], key=lambda p: len(p.parts), reverse=True):
        if not any(folder.iterdir()):
            folder.rmdir()
    for file in runtime.rglob('*.dll'):
        if re.match(r'(?i)^(vcruntime|msvcp|ucrtbase|api-ms-win-crt|vcomp|concrt).*\.dll$', file.name):
            raise ValueError('A Microsoft runtime DLL remains in the rehosted base: ' + str(file))
    manifest.write_text(json.dumps(parts, indent=2) + '\n', encoding='utf-8')
    (bundle / 'provenance/runtime-curation.json').write_text(json.dumps(dict(
        schema=1, originalPublisherPackages=list(ORIGINAL_PACKAGES), producerOnlyPackages=producer_only,
        note='Original upstream archives are acquired by the desktop; they are not release assets.'), indent=2) + '\n', encoding='utf-8')
    return parts


if __name__ == '__main__':
    import argparse
    import os
    from contextlib import nullcontext
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--bundle', required=True, type=Path)
    parser.add_argument('--inputs', required=True, type=Path)
    parser.add_argument('--zstd-library')
    args = parser.parse_args()
    inputs = json.loads(args.inputs.read_text(encoding='utf-8'))
    archives = {name: (value['url'], value['sha256'], Path(value['path'])) for name, value in inputs['archives'].items()}
    search = os.add_dll_directory(str(Path(args.zstd_library).parent)) if os.name == 'nt' and args.zstd_library else nullcontext()
    with search:
        curate(args.bundle, archives, Path(inputs['dtc']['path']), inputs['dtc']['url'], inputs['dtc']['sha256'], args.zstd_library)
