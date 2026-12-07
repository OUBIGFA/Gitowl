"""Validate reviewable native packaging inputs, not generated executables."""
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import struct
import unittest

ROOT = Path(__file__).resolve().parents[2]


class NativePackagingTests(unittest.TestCase):
    def test_preview_cannot_package_the_retired_research_runtime(self):
        shell = shutil.which('powershell.exe') or shutil.which('pwsh')
        if shell is None:
            self.skipTest('PowerShell is not available on this platform')
        installer = ROOT / 'output/release/Gitowl-0.1.0-Setup.exe'
        before = installer.read_bytes() if installer.is_file() else None
        result = subprocess.run(
            [shell, '-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', str(ROOT / 'script/build-native.ps1'), '-Preview'],
            cwd=ROOT, capture_output=True,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn(b'GITOWL_PREVIEW_NOT_READY', result.stderr)
        self.assertEqual(installer.read_bytes() if installer.is_file() else None, before)

    def test_runtime_resources_use_go_without_shipping_node_or_electron(self):
        config = json.loads((ROOT / 'app/native/mygo.json').read_text(encoding='utf-8'))
        self.assertIn('../../output/native-runtime/backend', config['resources'])
        self.assertNotIn('../../output/native-runtime/desktop-kernel', config['resources'])
        self.assertNotIn('../../output/native-runtime/service', config['resources'])
        # MyGo v0.11.1 bundles Sqlitecore.dll automatically via MYGO_NATIVE_SQLITECORE
        # and rejects duplicate explicit resource declarations.
        self.assertNotIn('../../output/native-runtime/Sqlitecore.dll', config['resources'])
        manifest = json.loads((ROOT / 'third_party/native-runtimes.json').read_text(encoding='utf-8'))
        self.assertEqual(manifest['schemaVersion'], 4)
        self.assertEqual(manifest['node']['role'], 'build-tool-only')
        self.assertEqual(manifest['packaging']['originalCore'], 'desktop/desktop')
        self.assertFalse(manifest['packaging']['presentationComplete'])
        self.assertFalse(manifest['packaging']['previewReady'])
        self.assertTrue(manifest['packaging']['blockers'])
        self.assertNotIn('electron', manifest)
        self.assertEqual(manifest['host'], 'go')
        self.assertRegex(manifest['node']['executableSha256'], r'\A[0-9a-f]{64}\Z')
        self.assertRegex(manifest['node']['archiveSha256'], r'\A[0-9a-f]{64}\Z')
        packages = {item['package'] for item in manifest['bundledInputs']}
        self.assertEqual({'dugite', '@github/copilot-sdk-win32-x64'}, packages)
        libraries = {item['name']: item for item in manifest['nativeLibraries']}
        self.assertEqual(set(libraries), {'Sqlitecore', 'ImageMagick'})
        for item in libraries.values():
            self.assertRegex(item['sha256'], r'\A[0-9a-f]{64}\Z')
            self.assertTrue(item['source'].startswith('https://github.com/'))
        modules = {item['module'] for item in manifest['goModules']}
        self.assertIn('github.com/github/copilot-sdk/go', modules)
        self.assertIn('github.com/kettek/apng', modules)
        for item in manifest['bundledInputs']:
            lock = json.loads((ROOT / item['lockfile']).read_text(encoding='utf-8'))['packages'][item['lockKey']]
            self.assertEqual(item['version'], lock['version'])
            self.assertEqual(item['source'], lock['resolved'])
            self.assertEqual(item['integrity'], lock.get('integrity'))

    def test_fixed_product_identity_and_catalogs(self):
        config = json.loads((ROOT / 'app/native/mygo.json').read_text(encoding='utf-8'))
        self.assertEqual(config['name'], 'Gitowl')
        self.assertEqual(config['identifier'], 'io.github.oubigfa.gitowl')
        self.assertEqual(config['version'], '0.1.0')
        self.assertEqual(config['i18n']['source'], 'en')
        self.assertFalse(config['linux']['webview'])
        catalogs = {}
        for tag in ('en', 'zh-Hans', 'zh-Hant'):
            catalogs[tag] = json.loads((ROOT / 'app/native/locales' / (tag + '.json')).read_text(encoding='utf-8'))
        keys = lambda catalog: {key for key in catalog if not key.startswith('@')}
        self.assertEqual(keys(catalogs['en']), keys(catalogs['zh-Hans']))
        self.assertEqual(keys(catalogs['en']), keys(catalogs['zh-Hant']))
        for catalog in catalogs.values():
            self.assertTrue(all(isinstance(v, str) and v for k, v in catalog.items() if not k.startswith('@')))

    def test_ui_copy_has_no_sentence_periods_or_trailing_punctuation(self):
        # Inspect authored templates, never interpolated paths or user content.
        # Dots within URLs, filenames, versions and identifiers are not periods.
        punctuation = re.compile(r'[。．｡]|\.(?=\s|$|})|[.!?！？…,:;，：；、](?=\s*(?:$|\n|}))')
        violations = []
        for path in sorted((ROOT / 'app/native/locales').glob('*.json')):
            for key, value in json.loads(path.read_text(encoding='utf-8')).items():
                if not key.startswith('@') and punctuation.search(value):
                    violations.append(f'{path.name}:{key}: {value}')
        for path in sorted((ROOT / 'references').glob('native-ui-*-labels.json')):
            for key, translations in json.loads(path.read_text(encoding='utf-8')).items():
                for language, value in translations.items():
                    if punctuation.search(value):
                        violations.append(f'{path.name}:{key}/{language}: {value}')
        self.assertEqual(violations, [], '\n'.join(violations))

    def test_mygo_module_lock_matches_registration(self):
        mygo = json.loads((ROOT / 'third_party/mygo.json').read_text(encoding='utf-8'))
        go_mod = (ROOT / 'app/native/go.mod').read_text(encoding='utf-8')
        # Check version declarations without requiring a toolchain download;
        # accept both single-line and grouped Go require directives.
        module = re.escape(mygo['module'])
        versions = re.findall(r'(?m)^\s*(?:require\s+)?' + module + r'\s+(v\S+)', go_mod)
        self.assertEqual(versions, [mygo['version']])
        self.assertEqual(re.findall(r'(?m)^go\s+(\S+)', go_mod), [mygo['go']])
        self.assertNotRegex(go_mod, r'(?m)^\s*(?:replace\s+)?' + module + r'(?:\s+v\S+)?\s+=>')
        self.assertRegex(mygo['version'], r'\Av\d+\.\d+\.\d+\Z')
        self.assertRegex(mygo['revision'], r'\A[0-9a-f]{40}\Z')
        self.assertRegex(mygo['archive_sha256'], r'\A[0-9a-f]{64}\Z')

    def test_registered_patch_and_license_bytes(self):
        mygo = json.loads((ROOT / 'third_party/mygo.json').read_text(encoding='utf-8'))
        self.assertTrue(mygo['patches'])
        paths = []
        for patch in mygo['patches']:
            self.assertEqual(hashlib.sha256((ROOT / patch['path']).read_bytes()).hexdigest(), patch['sha256'])
            self.assertTrue(all(item['after'] for item in patch['files']))
            paths.extend(item['path'] for item in patch['files'])
        self.assertEqual(len(paths), len(set(paths)), 'Patches must have disjoint upstream inputs')
        runtime = json.loads((ROOT / 'third_party/native-runtimes.json').read_text(encoding='utf-8'))
        self.assertEqual(runtime['node']['version'], (ROOT / '.node-version').read_text().strip())
        modules = {module['module']: module for module in runtime['goModules']}
        self.assertEqual(modules['github.com/egoist/mygo']['version'], mygo['version'])
        for module in modules.values():
            self.assertTrue(module['licenses'])
            for record in module['licenses']:
                self.assertEqual(hashlib.sha256((ROOT / record['path']).read_bytes()).hexdigest(), record['sha256'])
        for record in runtime['lockfiles']:
            self.assertEqual(hashlib.sha256((ROOT / record['path']).read_text(encoding='utf-8').encode('utf-8')).hexdigest(), record['sha256'])

    def test_registered_native_icons(self):
        manifest = json.loads((ROOT / 'third_party/native-icons.json').read_text(encoding='utf-8'))
        self.assertEqual((manifest['name'], manifest['style']), ('solar-icons', 'Linear'))
        self.assertTrue(manifest['files'])
        registered = set()
        for item in manifest['files']:
            data = (ROOT / item['path']).read_bytes()
            self.assertEqual(hashlib.sha256(data).hexdigest(), item['sha256'])
            self.assertTrue(item['source'].startswith('packages/core/svgs/'))
            self.assertIn(b'currentColor', data)
            self.assertNotIn(b'"black"', data)
            registered.add(item['path'])
        for directory in ('app/native/icons', 'app/native/internal/arcmd/editor/icons'):
            shipped = {path.relative_to(ROOT).as_posix() for path in (ROOT / directory).glob('*.svg')}
            self.assertTrue(shipped)
            self.assertLessEqual(shipped, registered, 'Every shipped native icon must be registered')
        for key in ('licenseFile', 'thirdPartyLicenseFile'):
            sha_key = key.replace('File', 'Sha256')
            self.assertEqual(hashlib.sha256((ROOT / manifest[key]).read_bytes()).hexdigest(), manifest[sha_key])
        retained = manifest['retainedLucide']
        self.assertEqual(hashlib.sha256((ROOT / retained['licenseFile']).read_bytes()).hexdigest(), retained['licenseSha256'])

    def test_logo_is_the_user_supplied_original(self):
        research = json.loads((ROOT / 'third_party/research-sources.json').read_text(encoding='utf-8'))
        logo = research['product_logo']
        self.assertEqual(hashlib.sha256((ROOT / logo['tracked_source']).read_bytes()).hexdigest(), logo['sha256'])

    def test_brand_icon_sizes_and_package_resources(self):
        manifest = json.loads((ROOT / 'references/native-brand-icons.json').read_text(encoding='utf-8'))
        self.assertEqual(hashlib.sha256((ROOT / manifest['source']).read_bytes()).hexdigest(), manifest['sourceSha256'])
        sizes = set()
        for asset in manifest['assets']:
            data = (ROOT / asset['path']).read_bytes()
            self.assertEqual(hashlib.sha256(data).hexdigest(), asset['sha256'])
            if asset['path'].endswith('.png'):
                self.assertEqual(data[:8], b'\x89PNG\r\n\x1a\n')
                self.assertEqual(struct.unpack('>II', data[16:24]), (asset['size'], asset['size']))
                sizes.add(asset['size'])
            else:
                reserved, kind, count = struct.unpack('<HHH', data[:6])
                self.assertEqual((reserved, kind), (0, 1))
                ico_sizes = {data[6 + 16 * i] or 256 for i in range(count)}
        self.assertEqual(sizes, {16, 20, 24, 28, 32, 40, 48, 64, 96, 128, 192, 256, 512, 1024})
        self.assertEqual(ico_sizes, {size for size in sizes if size <= 256})
        config = json.loads((ROOT / 'app/native/mygo.json').read_text(encoding='utf-8'))
        self.assertIn('../static/logos/gitowl/icons', config['resources'])


if __name__ == '__main__':
    unittest.main()
