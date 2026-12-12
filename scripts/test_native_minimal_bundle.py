"""Protect the thin package's supported CPU profile and component metadata."""
import hashlib
import json
from pathlib import Path
import tarfile
import tempfile
import unittest

import native_minimal_bundle as minimal
import native_bundle_prototype as native


class NativeMinimalBundleTest(unittest.TestCase):
    def test_outputs_cannot_mutate_or_recursively_archive_the_input_bundle(self):
        with tempfile.TemporaryDirectory() as tmp:
            bundle = Path(tmp) / 'bundle'
            bundle.mkdir()
            with self.assertRaisesRegex(ValueError, 'outside the immutable'):
                minimal.build_minimal(bundle, bundle / 'nested-output')
            with self.assertRaisesRegex(ValueError, 'outside the immutable'):
                minimal.components(bundle, bundle / 'runtime/downloads')
            self.assertEqual(list(bundle.iterdir()), [])

    def test_sdk_keeps_only_supported_multilib_without_removing_common_files(self):
        for name in ["sdk_version", "cmake/zephyr/Zephyr-sdkConfig.cmake",
                     "arm-zephyr-eabi/bin/arm-zephyr-eabi-gcc.exe",
                     "arm-zephyr-eabi/arm-zephyr-eabi/include/stdio.h",
                     "arm-zephyr-eabi/lib/gcc/arm-zephyr-eabi/12.2.0/thumb",
                     "arm-zephyr-eabi/lib/gcc/arm-zephyr-eabi/12.2.0/thumb/v7e-m+fp/hard/libgcc.a"]:
            self.assertTrue(minimal.sdk_keep(name), name)
        for name in ["arm-zephyr-eabi/bin/arm-zephyr-eabi-gdb.exe",
                     "zephyr-sdk-x-hosttools-standalone.sh",
                     "arm-zephyr-eabi/lib/arm/v5te/hard/libgcc.a",
                     "arm-zephyr-eabi/lib/thumb/v8-m.main/hard/libgcc.a",
                     "arm-zephyr-eabi/lib/thumb/v7e-m+fp/softfp/libgcc.a"]:
            self.assertFalse(minimal.sdk_keep(name), name)

    def test_profile_pins_shared_sources_and_contains_no_manifest_imports(self):
        profile = json.loads(minimal.PROFILE.read_text())["manifest"]
        projects = {p["name"]: p for p in profile["projects"]}
        self.assertEqual(projects["zmk"]["revision"], native.ZMK)
        self.assertIn("hal_nordic", projects)
        self.assertIn("lvgl", projects)
        for p in projects.values():
            self.assertNotIn("import", p)
            self.assertEqual(len(p["revision"]), 40)
            int(p["revision"], 16)
            self.assertTrue(p["url"].startswith("https://github.com/"))

    def test_components_are_independent_verified_archives(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            bundle = root / "bundle"
            bundle.mkdir()
            (bundle / "provenance").mkdir()
            (bundle / "provenance/profile.json").write_text('{"profile":"fixture"}')
            metadata = {"zmkRevision": native.ZMK, "platform": "windows/amd64"}
            (bundle / "bundle.json").write_text(json.dumps(metadata))
            for kind in ["runtime", "sdk", "sources"]:
                (bundle / kind).mkdir()
                (bundle / kind / "fixture.txt").write_text(kind)
            catalog = minimal.components(bundle, root / "components")
            self.assertEqual(catalog["platform"], "windows/amd64")
            self.assertEqual(catalog["boards"], minimal.BOARDS)
            self.assertEqual({e['path'] for e in catalog['descriptorFiles']},
                             {'bundle.json', 'provenance/profile.json'})
            for entry in catalog['descriptorFiles']:
                data = (root / 'components' / entry['path']).read_bytes()
                self.assertEqual(entry['sha256'], hashlib.sha256(data).hexdigest())
            for entry in catalog["components"]:
                archive = root / "components" / entry["archive"]
                self.assertEqual(entry["sha256"], hashlib.sha256(archive.read_bytes()).hexdigest())
                self.assertEqual(entry["downloadBytes"], archive.stat().st_size)
                self.assertEqual(entry["unpackedBytes"], len(entry["kind"]))
                with tarfile.open(archive) as stream:
                    self.assertTrue(all(n.startswith(entry["kind"]) for n in stream.getnames()))
            with self.assertRaisesRegex(ValueError, "already exists"):
                minimal.components(bundle, root / "components")


if __name__ == "__main__":
    unittest.main()
