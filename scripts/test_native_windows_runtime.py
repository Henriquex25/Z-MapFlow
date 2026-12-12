import hashlib
import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
import zipfile

from native_windows_runtime import ORIGINAL_PACKAGES, component_identity, curate
from native_minimal_bundle import components


class WindowsRuntimeTest(unittest.TestCase):
    def fixture(self, root):
        bundle = root / 'bundle'
        (bundle / 'runtime/conda-meta').mkdir(parents=True)
        (bundle / 'provenance').mkdir()
        (bundle / 'bundle.json').write_text(json.dumps(dict(platform='windows/amd64', zmkRevision='a' * 40)))
        originals = {}
        for name in [*ORIGINAL_PACKAGES, '7za']:
            data = ('original ' + name).encode()
            path = 'Library/bin/' + name + '.exe'
            file = bundle / 'runtime' / path
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_bytes(data)
            archive = root / (name + '.tar.bz2')
            with tarfile.open(archive, 'w:bz2') as stream:
                files = {'info/index.json': json.dumps(dict(name=name, version='1', build='0')).encode(),
                         'info/paths.json': json.dumps(dict(paths=[dict(_path=path, size_in_bytes=len(data), path_type='hardlink', sha256=hashlib.sha256(data).hexdigest())])).encode(),
                         'info/licenses/LICENSE': b'original license', path: data}
                for p, content in files.items():
                    header = tarfile.TarInfo(p); header.size = len(content)
                    stream.addfile(header, io.BytesIO(content))
            sha = hashlib.sha256(archive.read_bytes()).hexdigest()
            url = 'https://original.example/' + archive.name
            record = dict(name=name, version='1', build='0', url=url, sha256=sha, files=[path])
            (bundle / 'runtime/conda-meta' / (name + '.json')).write_text(json.dumps(record))
            originals[name] = url, sha, archive
        dtc = root / 'dtc.zip'
        with zipfile.ZipFile(dtc, 'w') as stream:
            stream.writestr('dtc.exe', b'DTC')
        (bundle / 'runtime/Tools/dtc').mkdir(parents=True)
        (bundle / 'runtime/Tools/dtc/dtc.exe').write_bytes(b'DTC')
        return bundle, originals, dtc, 'https://original.example/dtc.zip', hashlib.sha256(dtc.read_bytes()).hexdigest()

    def test_only_original_files_are_omitted_and_schema_covers_upstream_size(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            bundle, originals, dtc, url, sha = self.fixture(root)
            parts = curate(bundle, originals, dtc, url, sha)
            self.assertEqual(len(parts), 5)
            self.assertFalse((bundle / 'runtime/Library').exists())
            self.assertFalse((bundle / 'runtime/conda-meta/7za.json').exists())
            self.assertTrue((bundle / 'runtime/conda-meta/git.json').is_file())
            self.assertEqual(parts[0]['unpackedBytes'], len(b'original gitoriginal license'))
            for name in ['sdk', 'sources']:
                (bundle / name).mkdir(); (bundle / name / 'fixture').write_text(name)
            catalog = components(bundle, root / 'components')
            self.assertEqual(catalog['schema'], 2)
            component = catalog['components'][0]
            self.assertEqual(component['upstream'], parts)
            self.assertEqual(component['id'], 'runtime-' + component_identity(component)[:16])
            self.assertGreater(component['unpackedBytes'], sum(p['unpackedBytes'] for p in parts))
            self.assertEqual(len(list((root / 'components').glob('*.tar.gz'))), 3)
            with self.assertRaisesRegex(ValueError, 'already curated'):
                curate(bundle, originals, dtc, url, sha)

    def test_relocated_or_modified_payload_is_rejected_before_deletion(self):
        for changed in ['runtime/Library/bin/git.exe', 'runtime/Tools/dtc/dtc.exe']:
            with self.subTest(changed=changed), tempfile.TemporaryDirectory() as tmp:
                bundle, originals, dtc, url, sha = self.fixture(Path(tmp))
                (bundle / changed).write_bytes(b'changed prefix or bytes')
                with self.assertRaisesRegex(ValueError, 'differs'):
                    curate(bundle, originals, dtc, url, sha)
                self.assertTrue((bundle / 'runtime/Library/bin/ucrt.exe').exists())
                self.assertFalse((bundle / 'provenance/runtime-upstreams.json').exists())

    def test_content_identity_covers_each_part_but_not_transport(self):
        c = dict(sha256='a'*64, downloadBytes=10, unpackedBytes=30, upstream=[dict(format='zip', prefix='runtime/Tools', sha256='b'*64, downloadBytes=5, unpackedBytes=20, url='https://a.example/tool')])
        identity = component_identity(c)
        c['upstream'][0]['url'] = 'https://b.example/tool'
        self.assertEqual(component_identity(c), identity)
        c['upstream'][0]['sha256'] = 'c'*64
        self.assertNotEqual(component_identity(c), identity)
