import hashlib
import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

from native_package_info import fetch, info_files, locked_packages


class PackageInfoTest(unittest.TestCase):
    def test_only_explicit_official_pinned_packages_are_accepted(self):
        with tempfile.TemporaryDirectory() as tmp:
            file = Path(tmp) / 'tools.lock'
            url = 'https://conda.anaconda.org/conda-forge/win-64/tool-1-0.conda'
            file.write_text('@EXPLICIT\n' + url + '#' + 'a' * 64 + '\n')
            self.assertEqual(locked_packages([file]), [(url, 'a' * 64)])
            for invalid in [url.replace('https:', 'http:'), url.replace('conda.anaconda.org', 'example.org'), url + '?x=1', url + '#unexpected']:
                file.write_text(invalid + '#' + 'a' * 64)
                with self.assertRaises(ValueError):
                    locked_packages([file])

    def test_collects_recipes_and_licenses_without_executing_build_scripts(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            file = root / 'tool.tar.bz2'
            with tarfile.open(file, 'w:bz2') as archive:
                for name, data in {'info/index.json': json.dumps(dict(name='tool', version='1', build='0', license='MIT')).encode(),
                                   'info/licenses/LICENSE': b'MIT notice', 'info/recipe/build.sh': b'exit 99',
                                   'bin/tool': b'not metadata'}.items():
                    member = tarfile.TarInfo(name)
                    member.size = len(data)
                    archive.addfile(member, io.BytesIO(data))
            index, files = info_files(file)
            self.assertEqual(index['license'], 'MIT')
            self.assertEqual(files['info/recipe/build.sh'], b'exit 99')
            self.assertNotIn('bin/tool', files)
            self.assertEqual(files['info/licenses/LICENSE'], b'MIT notice')

    def test_unsafe_info_paths_are_rejected_without_extracting_files(self):
        with tempfile.TemporaryDirectory() as tmp:
            file = Path(tmp) / 'unsafe.tar.bz2'
            with tarfile.open(file, 'w:bz2') as archive:
                member = tarfile.TarInfo('../outside')
                member.size = 1
                archive.addfile(member, io.BytesIO(b'x'))
            with self.assertRaisesRegex(ValueError, 'Unsafe conda info'):
                info_files(file)
            self.assertEqual([p.name for p in file.parent.iterdir()], ['unsafe.tar.bz2'])

    @patch('native_package_info.urlopen')
    def test_pin_verification_precedes_cache_publication_and_corruption_is_preserved(self, open_url):
        with tempfile.TemporaryDirectory() as tmp:
            cache = Path(tmp)
            url = 'https://conda.anaconda.org/conda-forge/win-64/tool-1-0.conda'
            digest = hashlib.sha256(b'expected').hexdigest()
            open_url.return_value = io.BytesIO(b'corrupt')
            with self.assertRaisesRegex(ValueError, 'Downloaded package differs'):
                fetch(url, digest, cache)
            self.assertEqual(list(cache.iterdir()), [])
            open_url.return_value = io.BytesIO(b'expected')
            file = fetch(url, digest, cache)
            self.assertEqual(file.read_bytes(), b'expected')
            file.write_bytes(b'changed')
            with self.assertRaisesRegex(ValueError, 'Cached package differs'):
                fetch(url, digest, cache)
            self.assertEqual(file.read_bytes(), b'changed')

    @patch('native_package_info.urlopen')
    def test_failed_network_request_leaves_no_partial_package(self, open_url):
        open_url.side_effect = OSError('offline')
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(OSError):
                fetch('https://conda.anaconda.org/conda-forge/win-64/tool.conda', 'a' * 64, Path(tmp))
            self.assertEqual(list(Path(tmp).iterdir()), [])

    def test_existing_partial_download_is_preserved(self):
        with tempfile.TemporaryDirectory() as tmp:
            cache = Path(tmp)
            partial = cache / ('a' * 16 + '-tool.conda.partial')
            partial.write_bytes(b'another attempt')
            with self.assertRaises(FileExistsError):
                fetch('https://conda.anaconda.org/conda-forge/win-64/tool.conda', 'a' * 64, cache)
            self.assertEqual(partial.read_bytes(), b'another attempt')
