import hashlib
import json
from pathlib import Path
import tempfile
import unittest

from native_distribution import stage


class NativeDistributionTest(unittest.TestCase):
    def fixture(self, root):
        source = root / "components"
        source.mkdir()
        (source / "provenance").mkdir()
        (source / "bundle.json").write_text(json.dumps({"toolchainId": "tools"}))
        (source / "provenance/host.lock").write_text("pinned")
        catalog = dict(schema=1, platform="linux/amd64", zmkRevision="a" * 40,
                       boards=["board"], components=[], descriptorFiles=[])
        for kind in ("sdk", "sources", "runtime"):
            data = kind.encode()
            (source / f"{kind}.tar.gz").write_bytes(data)
            sha = hashlib.sha256(data).hexdigest()
            catalog["components"].append(dict(kind=kind, id=f"{kind}-{sha[:16]}", archive=f"{kind}.tar.gz", sha256=sha, downloadBytes=len(data), unpackedBytes=len(data)))
        for name in ("bundle.json", "provenance/host.lock"):
            data = (source / name).read_bytes()
            catalog["descriptorFiles"].append(dict(path=name, sha256=hashlib.sha256(data).hexdigest(), bytes=len(data)))
        (source / "catalog.json").write_text(json.dumps(catalog))
        return source

    def test_flat_assets_preserve_hashes_and_produce_an_unpublished_trusted_entry(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = self.fixture(root)
            entry = stage(source, root / "output", "native-env-test")
            self.assertFalse(entry["published"])
            catalog_path = root / "output/native-linux-amd64-catalog.json"
            self.assertEqual(entry["id"], hashlib.sha256(catalog_path.read_bytes()).hexdigest())
            cat = json.loads(catalog_path.read_text())
            for component in cat["components"]:
                data = (root / "output" / component["archive"]).read_bytes()
                self.assertEqual(hashlib.sha256(data).hexdigest(), component["sha256"])
            for descriptor in cat["descriptorFiles"]:
                self.assertNotIn("/", descriptor["download"])
                self.assertEqual((source / descriptor["path"]).read_bytes(), (root / "output" / descriptor["download"]).read_bytes())
            with self.assertRaisesRegex(ValueError, "new directory"):
                stage(source, root / "output", "native-env-test")

    def test_corrupt_archives_and_app_release_tags_are_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = self.fixture(root)
            with self.assertRaisesRegex(ValueError, "prerelease"):
                stage(source, root / "bad-tag", "v0.4.0")
            (source / "sdk.tar.gz").write_bytes(b"changed")
            with self.assertRaisesRegex(ValueError, "Invalid package"):
                stage(source, root / "bad-archive", "native-env-test")

    def test_metadata_only_is_explicitly_not_installable(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = self.fixture(root)
            stage(source, root / "metadata", "native-env-test", metadata_only=True)
            self.assertEqual(list((root / "metadata").glob("*.tar.gz")), [])
            self.assertIn("METADATA ONLY", (root / "metadata/STAGING.txt").read_text())
