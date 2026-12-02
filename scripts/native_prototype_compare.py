#!/usr/bin/env python3
"""Compare image tools and private native tools under identical Linux resources.

Docker supplies one controlled test OS/filesystem for BOTH cases. This measures
compiler throughput, not desktop startup, downloads, or host-vs-VM overhead.
Inputs are prepared by the real Z-MapFlow generator; no firmware is flashed.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys
import tarfile
import time
import uuid


def inside():
    import yaml  # The official build image supplies the benchmark driver only.
    root = Path('/experiment')
    bundle = root / 'bundle'
    components = root / 'components'
    if components.exists():
        catalog = json.loads((components / 'catalog.json').read_text())
        bundle.mkdir()
        for entry in catalog['components']:
            archive = components / entry['archive']
            with archive.open('rb') as stream:
                digest = hashlib.file_digest(stream, 'sha256').hexdigest()
            if digest != entry['sha256']:
                raise RuntimeError('component checksum mismatch: ' + str(archive))
            with tarfile.open(archive) as stream:
                stream.extractall(bundle, filter='data')
        for entry in catalog['descriptorFiles']:
            path = Path(entry['path'])
            if path.is_absolute() or '..' in path.parts:
                raise ValueError('invalid descriptor path')
            data = (components / path).read_bytes()
            if hashlib.sha256(data).hexdigest() != entry['sha256']:
                raise RuntimeError('descriptor checksum mismatch: ' + str(path))
            (bundle / path).parent.mkdir(parents=True, exist_ok=True)
            (bundle / path).write_bytes(data)
        print('Verified and extracted component archives', flush=True)
    runtime = root / 'runtime'
    state = root / 'state'
    for name in ['home', 'cache', 'tmp', 'config']:
        (state / name).mkdir(parents=True, exist_ok=True)
    env = dict(PATH=str(runtime / 'bin'), LD_LIBRARY_PATH=str(runtime / 'lib'),
               HOME=str(state / 'home'), TMPDIR=str(state / 'tmp'),
               XDG_CONFIG_HOME=str(state / 'config'), XDG_CACHE_HOME=str(state / 'cache'),
               LANG='C.UTF-8', LC_ALL='C.UTF-8', PYTHONNOUSERSITE='1', PYTHONDONTWRITEBYTECODE='1',
               PYTHONUTF8='1', PYTHONIOENCODING='utf-8',
               GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL='/dev/null', GIT_OPTIONAL_LOCKS='0',
               WEST_CONFIG_SYSTEM='/dev/null', WEST_CONFIG_GLOBAL='/dev/null',
               ZEPHYR_BASE=str(bundle / 'sources/zephyr'), ZEPHYR_TOOLCHAIN_VARIANT='zephyr',
               CMAKE_GENERATOR='Ninja', CMAKE_BUILD_PARALLEL_LEVEL='2', CCACHE_DISABLE='1')
    # Prepare the relocation once; this phase is recorded outside build timings.
    prepare = time.monotonic()
    shutil.copytree(bundle / 'runtime', runtime, symlinks=True)
    subprocess.run([runtime / 'bin/python', '-I', '-B', '-X', 'utf8', runtime / 'bin/conda-unpack'], env=env, check=True)
    setup_seconds = time.monotonic() - prepare
    config = root / 'config'
    targets = yaml.safe_load((config / 'build.yaml').read_text())['include']
    config_hash = hashlib.sha256()
    for path in sorted(config.rglob('*')):
        if path.is_file():
            config_hash.update(path.relative_to(config).as_posix().encode() + b'\0' + path.read_bytes())
    output = root / 'results'
    output.mkdir()
    report = {'scope': 'same-container compiler comparison; not end-user total build latency',
              'cpus': 2, 'memoryBytes': 2147483648, 'compilerJobs': 2,
              'pristine': True, 'ccache': False, 'network': False,
              'configSha256': config_hash.hexdigest(), 'runtimeSetupSeconds': setup_seconds,
              'runs': []}
    central = bundle / 'sources/zmk/app/src/split/bluetooth/central.c'
    central_hash = hashlib.sha256(central.read_bytes()).hexdigest()
    for mode in ['docker-tools', 'native-tools']:
        # Same build paths/filesystem, with identical empty compiler state each run.
        shutil.rmtree(root / 'build', ignore_errors=True)
        for name in ['home', 'cache', 'tmp', 'config']:
            shutil.rmtree(state / name)
            (state / name).mkdir()
        current = dict(env)
        if mode == 'docker-tools':
            current['PATH'] = os.environ['PATH']
            current.pop('LD_LIBRARY_PATH')
            current['ZEPHYR_SDK_INSTALL_DIR'] = '/opt/zephyr-sdk-0.16.9'
            launcher = ['west']
            ninja, dtc = shutil.which('ninja'), shutil.which('dtc')
            python = shutil.which('python3')
        else:
            current['ZEPHYR_SDK_INSTALL_DIR'] = str(bundle / 'sdk')
            python = str(runtime / 'bin/python')
            launcher = [python, '-I', '-B', '-X', 'utf8', '-m', 'west']
            ninja, dtc = str(runtime / 'bin/ninja'), str(runtime / 'bin/dtc')
        result = {'mode': mode, 'targets': []}
        started = time.monotonic()
        with (output / (mode + '.log')).open('w') as log:
            for target in targets:
                name = target['artifact-name']
                build = root / 'build' / name
                args = launcher + ['build', '-p', 'always', '-s', str(bundle / 'sources/zmk/app'),
                                    '-d', str(build), '-b', target['board']]
                for snippet in target.get('snippet', '').split():
                    args += ['-S', snippet]
                args += ['--', '-DSHIELD=' + target['shield'], '-DZMK_CONFIG=' + str(config)]
                args += shlex.split(target.get('cmake-args', ''))
                args += ['-DZephyr_DIR=' + str(bundle / 'sources/zephyr/share/zephyr-package/cmake'),
                         '-DPYTHON_EXECUTABLE=' + python, '-DCMAKE_MAKE_PROGRAM=' + ninja,
                         '-DZMK_EXTRA_MODULES=' + str(config)]
                if dtc:
                    args += ['-DDTC=' + dtc]
                print(mode, name, flush=True)
                phase = time.monotonic()
                subprocess.run(args, cwd=bundle / 'sources', env=current,
                               stdout=log, stderr=subprocess.STDOUT, check=True)
                uf2 = build / 'zephyr/zmk.uf2'
                # Real format/family check, independent of a successful compiler exit.
                data = uf2.read_bytes()
                if len(data) % 512 or len(data) < 512:
                    raise RuntimeError('invalid UF2 size: ' + name)
                for offset in range(0, len(data), 512):
                    block = data[offset:offset + 512]
                    if block[:8] != bytes.fromhex('5546320a57515d9e') or block[508:] != bytes.fromhex('306fb10a'):
                        raise RuntimeError('invalid UF2 magic: ' + name)
                    if int.from_bytes(block[28:32], 'little') != 0xADA52840:
                        raise RuntimeError('invalid nRF52840 UF2 family: ' + name)
                destination = output / mode
                destination.mkdir(exist_ok=True)
                shutil.copy2(uf2, destination / (name + '.uf2'))
                shutil.copy2(build / 'zephyr/.config', destination / (name + '.config'))
                result['targets'].append({'name': name, 'seconds': time.monotonic() - phase,
                                          'bytes': len(data), 'sha256': hashlib.sha256(data).hexdigest()})
        result['seconds'] = time.monotonic() - started
        report['runs'].append(result)
        (output / 'report.json').write_text(json.dumps(report, indent=2) + '\n')
    if hashlib.sha256(central.read_bytes()).hexdigest() != central_hash:
        raise RuntimeError('benchmark modified upstream central source')
    report['centralSha256'] = central_hash
    (output / 'report.json').write_text(json.dumps(report, indent=2) + '\n')
    print(json.dumps(report, indent=2), flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    inputs = parser.add_mutually_exclusive_group(required=True)
    inputs.add_argument('--bundle', type=Path)
    inputs.add_argument('--components', type=Path, help='verify and assemble prepared component archives')
    parser.add_argument('--config', type=Path, required=True, help='generated config containing build.yaml')
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--image', default='zmkfirmware/zmk-build-arm:4.1')
    args = parser.parse_args()
    output = args.work.resolve()
    if output.exists():
        parser.error('use a fresh result directory')
    output.mkdir(parents=True)
    name = 'zmapflow-native-compare-' + uuid.uuid4().hex[:12]
    volume = name + '-data'
    image = subprocess.check_output(['docker', 'image', 'inspect', args.image, '--format', '{{.Id}}'], text=True).strip()
    (output / 'fixture.json').write_text(json.dumps({'container': name, 'volume': volume, 'image': image}, indent=2))
    subprocess.run(['docker', 'volume', 'create', volume], check=True)
    try:
        subprocess.run(['docker', 'run', '-d', '--name', name, '--network', 'none',
                        '--read-only', '--cpus', '2', '--memory', '2g', '--pids-limit', '256',
                        '--user', '0', '--cap-drop', 'ALL', '--cap-add', 'DAC_OVERRIDE', '--security-opt', 'no-new-privileges',
                        '--mount', 'type=volume,src=' + volume + ',dst=/experiment',
                        args.image, '/bin/sleep', 'infinity'], check=True)
        package = (args.components.resolve(), 'components') if args.components else (args.bundle.resolve(), 'bundle')
        for source, dest in [package, (args.config.resolve(), 'config'),
                             (Path(__file__).resolve(), 'compare.py')]:
            subprocess.run(['docker', 'cp', str(source), name + ':/experiment/' + dest], check=True)
        try:
            subprocess.run(['docker', 'exec', name, 'python3', '/experiment/compare.py', '--inside'], check=True)
        finally:
            subprocess.run(['docker', 'cp', name + ':/experiment/results', str(output / 'results')], check=False)
    finally:
        subprocess.run(['docker', 'rm', '-f', name], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        subprocess.run(['docker', 'volume', 'rm', volume], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)


if __name__ == '__main__':
    if sys.argv[1:] == ['--inside']:
        inside()
    else:
        main()
