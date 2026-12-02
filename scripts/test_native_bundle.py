"""Check the producer's integrity and extraction boundaries without downloads."""
import hashlib
import io
import json
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch

import native_bundle_prototype as native


class NativeBundleTest(unittest.TestCase):
    def test_seed_file_survives_removing_original(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            seed, bundled = root / "seed", root / "bundled"
            seed.write_bytes(b"immutable prepared source")
            native.link_or_copy(seed, bundled)
            seed.unlink()
            self.assertEqual(bundled.read_bytes(), b"immutable prepared source")

    def test_toolchain_identity_changes_with_provenance(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            provenance = root / "provenance"
            provenance.mkdir()
            record = provenance / "fixture.lock"
            record.write_text("version-one")
            native.write_manifest(root)
            before = json.loads((root / "bundle.json").read_text())["toolchainId"]
            record.write_text("version-two")
            native.write_manifest(root)
            after = json.loads((root / "bundle.json").read_text())["toolchainId"]
            self.assertNotEqual(before, after)

    def test_cached_download_is_verified_and_tampering_is_rejected(self):
        with tempfile.TemporaryDirectory() as tmp:
            cache = Path(tmp)
            data = b"verified fixture"
            path = cache / "tool.tar.gz"
            path.write_bytes(data)
            digest = hashlib.sha256(data).hexdigest()
            with patch.object(native.urllib.request, "urlretrieve") as network:
                self.assertEqual(native.download("https://example.org/tool.tar.gz", digest, cache), path)
                network.assert_not_called()
                path.write_bytes(b"tampered")
                with self.assertRaisesRegex(RuntimeError, "SHA-256 mismatch"):
                    native.download("https://example.org/tool.tar.gz", digest, cache)

    def test_archive_cannot_escape_destination(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            archive = root / "fixture.tar"
            with tarfile.open(archive, "w") as stream:
                entry = tarfile.TarInfo("../outside")
                entry.size = 1
                stream.addfile(entry, io.BytesIO(b"x"))
            with self.assertRaises(tarfile.FilterError):
                native.extract(archive, root / "bundle")
            self.assertFalse((root / "outside").exists())

    def test_host_lock_pins_every_artifact_with_sha256(self):
        for name in ["host-tools-linux-64.lock", "host-tools-win-64.lock"]:
            with self.subTest(lock=name):
                lock = Path(__file__).parent / "native-prototype" / name
                lines = lock.read_text().splitlines()
                self.assertEqual(lines[0], "@EXPLICIT")
                self.assertGreater(len(lines), 10)
                for line in lines[1:]:
                    url, digest = line.rsplit("#", 1)
                    self.assertTrue(url.startswith("https://conda.anaconda.org/conda-forge/"))
                    self.assertEqual(len(digest), 64)
                    int(digest, 16)


if __name__ == "__main__":
    unittest.main()
