#!/usr/bin/env python3
"""Collect original conda package recipes/licenses for native release review.

Maintainer tool only: downloads exactly the explicit lockfile archives, checks
SHA-256 and copies bounded regular info files. Never executes package scripts,
installs packages, changes compiler archives or approves redistribution.
Reading .conda metadata requires libzstd on this maintainer's machine.
"""
import argparse
from concurrent.futures import ThreadPoolExecutor
import ctypes
import ctypes.util
import hashlib
import io
import json
from pathlib import Path, PurePosixPath
import re
import tarfile
from urllib.parse import urlparse
from urllib.request import urlopen
import zipfile

from native_distribution import sha


def locked_packages(files):
    packages = {}
    for file in files:
        for line in file.read_text(encoding='utf-8').splitlines():
            if not line or line.startswith(('#', '@')):
                continue
            url, sep, digest = line.rpartition('#')
            parsed = urlparse(url)
            if not sep or not re.fullmatch('[0-9a-f]{64}', digest) or parsed.scheme != 'https' or parsed.netloc != 'conda.anaconda.org' or not re.fullmatch(r'/conda-forge/(linux-64|win-64|noarch)/[A-Za-z0-9_.-]+\.(conda|tar\.bz2)', parsed.path) or parsed.query or parsed.fragment:
                raise ValueError('Expected a pinned official conda-forge package URL')
            if url in packages and packages[url] != digest:
                raise ValueError('Conflicting package pins')
            packages[url] = digest
    return sorted(packages.items())


def fetch(url, digest, cache):
    file = cache / (digest[:16] + '-' + url.rsplit('/', 1)[-1])
    if file.exists() or file.is_symlink():
        if file.is_symlink() or sha(file) != digest:
            raise ValueError('Cached package differs from its locked SHA-256')
        return file
    temporary = file.with_name(file.name + '.partial')
    owned = False
    try:
        with temporary.open('xb') as target:
            owned = True
            with urlopen(url, timeout=60) as response:
                total = 0
                while data := response.read(1 << 20):
                    total += len(data)
                    if total > 1 << 30:
                        raise ValueError('Oversized upstream package')
                    target.write(data)
    except BaseException:
        if owned:
            temporary.unlink(missing_ok=True)
        raise
    if sha(temporary) != digest:
        temporary.unlink()
        raise ValueError('Downloaded package differs from its locked SHA-256')
    temporary.rename(file)
    return file


def unzstd(data, library=None):
    library = library or ctypes.util.find_library('zstd') or ctypes.util.find_library('libzstd')
    if not library:
        raise ValueError('This maintainer tool needs libzstd to read .conda metadata')
    lib = ctypes.CDLL(library)
    lib.ZSTD_getFrameContentSize.argtypes = [ctypes.c_void_p, ctypes.c_size_t]
    lib.ZSTD_getFrameContentSize.restype = ctypes.c_ulonglong
    size = lib.ZSTD_getFrameContentSize(data, len(data))
    if size > 64 << 20:
        raise ValueError('Unknown or oversized conda info frame')
    output = ctypes.create_string_buffer(size)
    lib.ZSTD_decompress.argtypes = [ctypes.c_void_p, ctypes.c_size_t, ctypes.c_void_p, ctypes.c_size_t]
    lib.ZSTD_decompress.restype = ctypes.c_size_t
    actual = lib.ZSTD_decompress(output, size, data, len(data))
    if actual != size:
        raise ValueError('Invalid conda info frame')
    return output.raw


def info_files(file, library=None):
    if file.name.endswith('.conda'):
        with zipfile.ZipFile(file) as archive:
            names = [n for n in archive.namelist() if re.fullmatch(r'info-[A-Za-z0-9_.-]+\.tar\.zst', n)]
            if len(names) != 1 or archive.getinfo(names[0]).file_size > 32 << 20:
                raise ValueError('Invalid conda info archive')
            data = unzstd(archive.read(names[0]), library)
        archive = tarfile.open(fileobj=io.BytesIO(data), mode='r:')
    else:
        archive = tarfile.open(file, 'r:bz2')
    selected = {}
    total = 0
    with archive:
        for member in archive:
            path = PurePosixPath(member.name)
            if path.is_absolute() or '..' in path.parts or '\\' in member.name or ':' in member.name:
                raise ValueError('Unsafe conda info path')
            if not (str(path).startswith(('info/recipe/', 'info/licenses/')) or str(path) in ['info/index.json', 'info/about.json', 'info/hash_input.json', 'info/paths.json', 'info/files', 'info/has_prefix']):
                continue
            if member.isdir():
                continue
            total += member.size
            if not member.isfile() or member.size > 16 << 20 or total > 64 << 20 or str(path) in selected:
                raise ValueError('Invalid, oversized or duplicate conda info file')
            selected[str(path)] = archive.extractfile(member).read()
    index = json.loads(selected['info/index.json'])
    return index, selected


def collect(locks, cache, output):
    if output.exists():
        raise ValueError('Use a new package-info review directory')
    packages = locked_packages(locks)
    cache.mkdir(parents=True, exist_ok=True)

    def inspect(package):
        url, digest = package
        file = fetch(url, digest, cache)
        index, files = info_files(file)
        return url, digest, index, files

    output.mkdir(parents=True)
    report = dict(schema=1, status='review-required', packages=[])
    with ThreadPoolExecutor(max_workers=4) as pool:
        for url, digest, index, files in pool.map(inspect, packages):
            folder = output / digest
            folder.mkdir()
            for name, data in sorted(files.items()):
                file = folder / name
                file.parent.mkdir(parents=True, exist_ok=True)
                file.write_bytes(data)
            record = dict(url=url, sha256=digest, name=index['name'], version=index['version'],
                          build=index['build'], license=index.get('license'), files=[dict(path=n,
                          sha256=hashlib.sha256(data).hexdigest(), bytes=len(data)) for n, data in sorted(files.items())])
            report['packages'].append(record)
            print(index['name'], index['version'], index.get('license'), flush=True)
    (output / 'package-info-index.json').write_text(json.dumps(report, indent=2) + '\n', encoding='utf-8')
    return report


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('locks', nargs='+', type=Path)
    parser.add_argument('--cache', required=True, type=Path)
    parser.add_argument('--output', required=True, type=Path)
    args = parser.parse_args()
    collect(args.locks, args.cache, args.output)


class ZstdStream(io.RawIOBase):
    """Bounded streaming reader for maintainer-side original package inspection."""
    def __init__(self, source, library=None):
        class Buffer(ctypes.Structure):
            _fields_ = [('data', ctypes.c_void_p), ('size', ctypes.c_size_t), ('pos', ctypes.c_size_t)]
        library = library or ctypes.util.find_library('zstd') or ctypes.util.find_library('libzstd')
        if not library:
            raise ValueError('Original package inspection needs private libzstd')
        self.lib = ctypes.CDLL(library)
        self.lib.ZSTD_createDStream.restype = ctypes.c_void_p
        self.lib.ZSTD_initDStream.argtypes = [ctypes.c_void_p]
        self.lib.ZSTD_initDStream.restype = ctypes.c_size_t
        self.lib.ZSTD_decompressStream.argtypes = [ctypes.c_void_p, ctypes.POINTER(Buffer), ctypes.POINTER(Buffer)]
        self.lib.ZSTD_decompressStream.restype = ctypes.c_size_t
        self.lib.ZSTD_freeDStream.argtypes = [ctypes.c_void_p]
        self.lib.ZSTD_isError.argtypes = [ctypes.c_size_t]
        self.lib.ZSTD_isError.restype = ctypes.c_uint
        self.context = self.lib.ZSTD_createDStream()
        if not self.context:
            raise MemoryError('Cannot create original package decoder')
        self.Buffer, self.source = Buffer, source
        self.input = Buffer(None, 0, 0)
        self.chunk, self.hint, self.total = None, self.lib.ZSTD_initDStream(self.context), 0

    def readable(self):
        return True

    def readinto(self, output):
        if not output:
            return 0
        while True:
            if self.input.pos == self.input.size:
                data = self.source.read(1 << 20)
                if not data:
                    if self.hint:
                        raise ValueError('Truncated original package stream')
                    return 0
                self.chunk = ctypes.create_string_buffer(data)
                self.input = self.Buffer(ctypes.addressof(self.chunk), len(data), 0)
            raw = (ctypes.c_char * len(output)).from_buffer(output)
            target = self.Buffer(ctypes.addressof(raw), len(output), 0)
            self.hint = self.lib.ZSTD_decompressStream(self.context, ctypes.byref(target), ctypes.byref(self.input))
            self.total += target.pos
            if self.lib.ZSTD_isError(self.hint) or self.total > 2 << 30:
                raise ValueError('Invalid/oversized original package stream')
            if target.pos:
                return target.pos

    def close(self):
        if not self.closed:
            self.lib.ZSTD_freeDStream(self.context)
        super().close()


def payload_size(file, library=None):
    """Count actual payload headers; paths.json can omit shipped license files."""
    from contextlib import ExitStack
    with ExitStack() as stack:
        conda = file.name.endswith('.conda')
        if conda:
            archive = stack.enter_context(zipfile.ZipFile(file))
            names = [n for n in archive.namelist() if re.fullmatch(r'pkg-[A-Za-z0-9_.-]+\.tar\.zst', n)]
            if len(names) != 1:
                raise ValueError('Invalid original package payload')
            source = stack.enter_context(archive.open(names[0]))
            reader = stack.enter_context(io.BufferedReader(ZstdStream(source, library)))
            stream = stack.enter_context(tarfile.open(fileobj=reader, mode='r|'))
        else:
            stream = stack.enter_context(tarfile.open(file, 'r|bz2'))
        total = 0
        for member in stream:
            path = PurePosixPath(member.name)
            if path.is_absolute() or '..' in path.parts or '\\' in member.name or ':' in member.name:
                raise ValueError('Unsafe original package payload path')
            if not conda and member.name.startswith('info/'):
                continue
            if member.isfile():
                total += member.size
            elif not member.isdir():
                raise ValueError('Unsupported original Windows payload link/type')
            if total > 2 << 30:
                raise ValueError('Oversized original package payload')
        if conda:
            while reader.read(1 << 20):
                pass  # Verify the compressed frame and ZIP CRC through EOF.
        return total
