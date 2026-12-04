import hashlib
import io
import json
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

from native_distribution import sha, stage
from native_notices import collect
from native_release import activate, candidate, draft, prepare, verify_plan


def package(root, platform, unsafe=False):
    """Small, real archives with the same provenance structure as the producer."""
    source = root / platform.replace('/', '-')
    source.mkdir()
    (source / 'provenance').mkdir()
    provenance = b'pinned tools\n'
    (source / 'provenance/host.lock').write_bytes(provenance)
    toolchain = hashlib.sha256(b'host.lock\0' + provenance + b'\0').hexdigest()
    (source / 'bundle.json').write_text(json.dumps({'toolchainId': toolchain}))
    catalog = dict(schema=1, platform=platform, zmkRevision='a' * 40,
                   boards=['board'], components=[], descriptorFiles=[])
    for kind in ['runtime', 'sdk', 'sources']:
        contents = {f'{kind}/LICENSE': b'Example shipped notice\n'}
        if kind == 'runtime':
            contents['runtime/site-packages/tool.dist-info/licenses/Apache-2.0.txt'] = b'Apache notice'
            contents['runtime/conda-meta/python.json'] = json.dumps(dict(
                name='python', version='3.12', license='Python-2.0', url='https://example.org/package')).encode()
            contents['runtime/site-packages/tool.dist-info/METADATA'] = b'Name: tool\nVersion: 1.0\nLicense: MIT\n'
        if unsafe and kind == 'sdk':
            contents['../LICENSE'] = b'unsafe'
        archive = source / f'{kind}.tar.gz'
        with tarfile.open(archive, 'w:gz') as stream:
            for path, data in contents.items():
                member = tarfile.TarInfo(path)
                member.size = len(data)
                stream.addfile(member, io.BytesIO(data))
        catalog['components'].append(dict(kind=kind, id=f'{kind}-{sha(archive)[:16]}',
            archive=archive.name, sha256=sha(archive), downloadBytes=archive.stat().st_size,
            unpackedBytes=sum(map(len, contents.values()))))
    for name in ['bundle.json', 'provenance/host.lock']:
        file = source / name
        catalog['descriptorFiles'].append(dict(path=name, sha256=sha(file), bytes=file.stat().st_size))
    (source / 'catalog.json').write_text(json.dumps(catalog))
    output = root / (source.name + '-staged')
    entry = stage(source, output, 'native-env-test')
    return output, entry


class NativeReleaseTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.folders, entries = [], []
        for platform in ['linux/amd64', 'windows/amd64']:
            folder, entry = package(self.root, platform)
            collect(folder)
            self.folders.append(folder)
            entries.append(entry)
        self.registry = self.root / 'registry.json'
        self.registry.write_text(json.dumps(entries))
        self.output = self.root / 'candidate'
        self.plan = prepare(self.folders, self.registry, self.output, 'b' * 40)

    def approved(self):
        self.plan['review']['noticesAndSourcesApproved'] = True
        (self.output / 'native-release-plan.json').write_text(json.dumps(self.plan))

    def release(self, **changes):
        value = dict(draft=False, prerelease=True, tag_name=self.plan['tag'],
                     target_commitish=self.plan['commit'], assets=[dict(name=a['name'],
                     digest='sha256:' + a['sha256']) for a in self.plan['assets']])
        value.update(changes)
        return json.dumps(value).encode()

    def test_candidate_preserves_pins_and_does_not_modify_registry_or_source(self):
        self.assertEqual(verify_plan(self.output), self.plan)
        self.assertFalse(any(e['published'] for e in json.loads(self.registry.read_text())))
        asset = next(self.folders[0].glob('*.tar.gz'))
        (self.output / asset.name).write_bytes(b'changed')
        self.assertNotEqual(sha(asset), sha(self.output / asset.name))
        with self.assertRaisesRegex(ValueError, 'corrupt or modified'):
            verify_plan(self.output)
        with self.assertRaisesRegex(ValueError, 'new release-candidate'):
            prepare(self.folders, self.registry, self.output, 'b' * 40)

    def test_changed_registry_and_provenance_are_rejected_before_output(self):
        entry = json.loads((self.folders[0] / 'registry-entry.json').read_text())
        entry['toolchainId'] = 'changed'
        with self.assertRaisesRegex(ValueError, 'Toolchain provenance'):
            candidate(self.folders[0], [entry], entry)
        entry['boards'] = ['changed']
        with self.assertRaisesRegex(ValueError, 'mismatch: boards'):
            candidate(self.folders[0], [entry], entry)
        with self.assertRaisesRegex(ValueError, 'full reviewed commit'):
            prepare(self.folders, self.registry, self.root / 'bad', 'main')
        self.assertFalse((self.root / 'bad').exists())

    def test_extra_and_duplicate_upload_assets_are_rejected(self):
        self.plan['assets'].append(self.plan['assets'][0])
        (self.output / 'native-release-plan.json').write_text(json.dumps(self.plan))
        with self.assertRaisesRegex(ValueError, 'asset list'):
            verify_plan(self.output)

    def test_missing_notices_do_not_make_a_candidate(self):
        next(self.folders[0].glob('*notices.zip')).unlink()
        with self.assertRaisesRegex(ValueError, 'Collect third-party'):
            prepare(self.folders, self.registry, self.root / 'missing', 'b' * 40)
        self.assertFalse((self.root / 'missing').exists())

    def test_explicit_third_party_review_assets_are_pinned_and_checked(self):
        support = self.root / 'native-third-party-review.json'
        support.write_text('{"status":"review-required"}')
        folder = self.root / 'with-support'
        plan = prepare(self.folders, self.registry, folder, 'b' * 40, [support])
        self.assertEqual(verify_plan(folder), plan)
        self.assertEqual(plan['supportingAssets'][0]['name'], support.name)
        self.assertFalse(plan['review']['noticesAndSourcesApproved'])
        (folder / support.name).write_text('changed')
        with self.assertRaisesRegex(ValueError, 'modified asset'):
            verify_plan(folder)
        with self.assertRaisesRegex(ValueError, 'Invalid or duplicate third-party'):
            prepare(self.folders, self.registry, self.root / 'duplicate-support', 'b' * 40, [support, support])

    def test_notice_inventory_from_another_environment_is_rejected(self):
        file = next(self.folders[0].glob('*components.json'))
        report = json.loads(file.read_text())
        report['environmentId'] = 'another-environment'
        file.write_text(json.dumps(report))
        with self.assertRaisesRegex(ValueError, 'Notice inventory'):
            prepare(self.folders, self.registry, self.root / 'wrong-notices', 'b' * 40)
        self.assertFalse((self.root / 'wrong-notices').exists())

    @patch('native_release.subprocess.run')
    def test_release_lookup_failure_never_creates_a_draft(self, run):
        run.return_value = subprocess.CompletedProcess([], 1, '', 'HTTP 403: forbidden')
        with self.assertRaisesRegex(ValueError, 'no draft was created'):
            draft(self.output)
        self.assertEqual(run.call_count, 1)

    @patch('native_release.subprocess.run')
    def test_existing_published_release_is_never_overwritten(self, run):
        run.return_value = subprocess.CompletedProcess([], 0, self.release().decode(), '')
        with self.assertRaisesRegex(ValueError, 'existing published/different'):
            draft(self.output)
        self.assertEqual(run.call_count, 1)

    @patch('native_release.subprocess.check_output')
    @patch('native_release.subprocess.run')
    def test_new_draft_is_private_prerelease_and_never_uploads_unlisted_files(self, run, check):
        def request(args, **kwargs):
            if args[:3] == ['gh', 'api', '--paginate']:
                return subprocess.CompletedProcess(args, 0, '', '')
            if args[:3] == ['gh', 'release', 'upload']:
                return subprocess.CompletedProcess(args, 0, '', '')
            return subprocess.CompletedProcess(args, 1, '', 'HTTP 404: not found')
        run.side_effect = request
        def create(args, **kwargs):
            payload = json.loads(Path(args[-1]).read_text())
            self.assertIs(payload['draft'], True)
            self.assertIs(payload['prerelease'], True)
            self.assertEqual(payload['make_latest'], 'false')
            self.assertEqual(payload['target_commitish'], 'b' * 40)
            return json.dumps(dict(assets=[], html_url='https://example.org/draft'))
        check.side_effect = create
        (self.output / 'unrelated-secret.txt').write_text('never upload')
        draft(self.output)
        commands = [call.args[0] for call in run.call_args_list[2:]]
        self.assertTrue(commands)
        self.assertTrue(all(c[1:3] == ['release', 'upload'] and '--clobber' not in c for c in commands))
        self.assertFalse(any('unrelated-secret' in str(c) for c in commands))

    @patch('native_release.subprocess.check_output')
    @patch('native_release.subprocess.run')
    def test_untagged_private_draft_is_found_without_creating_a_duplicate(self, run, check):
        assets = [dict(name=a['name'], digest='sha256:' + a['sha256']) for a in self.plan['assets']]
        for name in ['native-release-plan.json', 'native-environment-checksums.txt', 'REVIEW.md']:
            assets.append(dict(name=name, digest='sha256:' + sha(self.output / name)))
        release = json.loads(self.release(draft=True, html_url='https://example.org/draft', assets=assets))
        run.side_effect = [subprocess.CompletedProcess([], 1, '', 'HTTP 404: not found'),
                           subprocess.CompletedProcess([], 0, json.dumps(release) + '\n', '')]
        draft(self.output)
        self.assertEqual(run.call_count, 2)
        check.assert_not_called()

    @patch('native_release.subprocess.check_output')
    def test_activation_requires_review_and_public_prerelease(self, check):
        target = self.root / 'proposed.json'
        with self.assertRaisesRegex(ValueError, 'Review notices'):
            activate(self.output, self.registry, target)
        check.assert_not_called()
        self.approved()
        check.return_value = self.release(draft=True)
        with self.assertRaisesRegex(ValueError, 'Publish the reviewed'):
            activate(self.output, self.registry, target)
        self.assertFalse(target.exists())

    @patch('native_release.urlopen')
    @patch('native_release.subprocess.check_output')
    def test_activation_checks_anonymous_pins_and_only_writes_new_proposal(self, check, open_url):
        self.approved()
        check.return_value = self.release()
        def download(request, **kwargs):
            self.assertNotIn('Authorization', request.headers)
            return io.BytesIO((self.output / request.full_url.rsplit('/', 1)[-1]).read_bytes())
        open_url.side_effect = download
        original = self.registry.read_bytes()
        target = self.root / 'proposed.json'
        activate(self.output, self.registry, target)
        self.assertTrue(all(e['published'] for e in json.loads(target.read_text())))
        self.assertEqual(self.registry.read_bytes(), original)
        with self.assertRaisesRegex(ValueError, 'new review file'):
            activate(self.output, self.registry, target)
        self.assertEqual(open_url.call_count, 2)

    @patch('native_release.urlopen')
    @patch('native_release.subprocess.check_output')
    def test_changed_remote_bytes_or_registry_prevent_activation(self, check, open_url):
        self.approved()
        check.return_value = self.release(assets=[])
        with self.assertRaisesRegex(ValueError, 'digests'):
            activate(self.output, self.registry, self.root / 'bad.json')
        open_url.assert_not_called()
        check.return_value = self.release()
        open_url.return_value = io.BytesIO(b'corrupt catalog')
        with self.assertRaisesRegex(ValueError, 'Anonymous catalog'):
            activate(self.output, self.registry, self.root / 'bad.json')
        registry = json.loads(self.registry.read_text())
        registry.pop()
        self.registry.write_text(json.dumps(registry))
        with self.assertRaisesRegex(ValueError, 'missing from the app'):
            activate(self.output, self.registry, self.root / 'bad.json')
        self.assertFalse((self.root / 'bad.json').exists())


class NativeNoticesTest(unittest.TestCase):
    def test_large_conda_file_list_does_not_silently_omit_a_package(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder, entry = package(Path(tmp), 'windows/amd64')
            catalog_file = folder / entry['source']['url'].rsplit('/', 1)[-1]
            catalog = json.loads(catalog_file.read_text())
            component = next(c for c in catalog['components'] if c['kind'] == 'runtime')
            archive = folder / component['archive']
            data = json.dumps(dict(name='git', version='2.49', license='', files=['x' * (3 << 20)])).encode()
            with tarfile.open(archive, 'w:gz') as stream:
                member = tarfile.TarInfo('runtime/conda-meta/git.json')
                member.size = len(data)
                stream.addfile(member, io.BytesIO(data))
            component.update(sha256=sha(archive), downloadBytes=archive.stat().st_size)
            catalog_file.write_text(json.dumps(catalog))
            entry['id'] = sha(catalog_file)
            entry['source']['sha256'] = entry['id']
            (folder / 'registry-entry.json').write_text(json.dumps(entry))
            report, _ = collect(folder)
            records = json.loads(report.read_text())['condaPackages']
            self.assertEqual([p['name'] for p in records], ['git'])

    def test_collects_metadata_and_notices_without_modifying_archives(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder, entry = package(Path(tmp), 'linux/amd64')
            before = {p.name: sha(p) for p in folder.glob('*.tar.gz')}
            report_file, notices = collect(folder)
            report = json.loads(report_file.read_text())
            self.assertEqual(report['environmentId'], entry['id'])
            self.assertEqual(report['status'], 'review-required')
            self.assertEqual(report['condaPackages'][0]['name'], 'python')
            self.assertEqual(report['pythonDistributions'][0]['Name'], 'tool')
            with zipfile.ZipFile(notices) as archive:
                self.assertEqual(len(archive.namelist()), 4)
                self.assertEqual(archive.read('runtime/LICENSE'), b'Example shipped notice\n')
                self.assertEqual(archive.read('runtime/site-packages/tool.dist-info/licenses/Apache-2.0.txt'), b'Apache notice')
            self.assertEqual(before, {p.name: sha(p) for p in folder.glob('*.tar.gz')})
            with self.assertRaisesRegex(ValueError, 'already exist'):
                collect(folder)

    def test_unsafe_archive_input_leaves_no_partial_notice_outputs(self):
        with tempfile.TemporaryDirectory() as tmp:
            folder, _ = package(Path(tmp), 'linux/amd64', unsafe=True)
            with self.assertRaisesRegex(ValueError, 'Unsafe archive path'):
                collect(folder)
            self.assertEqual(list(folder.glob('*notices.zip')), [])
            self.assertEqual(list(folder.glob('*components.json')), [])


if __name__ == '__main__':
    unittest.main()
