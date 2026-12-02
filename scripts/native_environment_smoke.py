#!/usr/bin/env python3
"""Exercise real managed downloads, offline compilation and portable relocation.

Serves only the prepared component directory on literal loopback. It never reads
the desktop project, publishes packages, changes preferences or flashes hardware.
"""
import argparse
from functools import partial
import hashlib
from http.server import SimpleHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import shutil
import subprocess
import threading


def run(command, log):
    with log.open('w', encoding='utf-8') as stream:
        subprocess.run(list(map(str, command)), stdout=stream, stderr=subprocess.STDOUT, check=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--components', type=Path, required=True)
    parser.add_argument('--manager', type=Path, required=True)
    parser.add_argument('--probe', type=Path, required=True)
    parser.add_argument('--work', type=Path, required=True)
    parser.add_argument('--skip-move-build', action='store_true')
    args = parser.parse_args()
    root = args.work.resolve()
    if root.exists():
        parser.error('use a fresh smoke-test directory')
    root.mkdir(parents=True)
    components = args.components.resolve()
    pin = hashlib.sha256((components / 'catalog.json').read_bytes()).hexdigest()
    store = root / 'env'
    manager, probe = args.manager.resolve(), args.probe.resolve()
    requests = []
    request_lock = threading.Lock()

    class Handler(SimpleHTTPRequestHandler):
        def do_GET(self):
            with request_lock:
                requests.append(self.path)
            return super().do_GET()

        def log_message(self, *_):
            pass

    server = ThreadingHTTPServer(('127.0.0.1', 0), partial(Handler, directory=str(components)))
    worker = threading.Thread(target=server.serve_forever, daemon=True)
    worker.start()
    url = f'http://127.0.0.1:{server.server_port}/catalog.json'
    install = [manager, 'install', '--root', store, '--catalog-url', url,
               '--catalog-sha256', pin, '--allow-loopback-http']
    try:
        print('Installing from verified component downloads', flush=True)
        run(install, root / 'install.log')
    finally:
        server.shutdown()
        server.server_close()
        worker.join()
    print('HTTP server stopped; subsequent operations must be offline', flush=True)
    run(install, root / 'offline-reuse.log')
    run([manager, 'verify', '--root', store, '--id', pin], root / 'verify.log')

    def build(environment, work, extra):
        command = [probe, '--environment', environment, '--catalog-url', url,
                   '--catalog-sha256', pin, '--allow-loopback-http', '--work', work]
        # Host settings are deliberately unusable; native tools are private.
        env = dict(os.environ, PATH=os.environ.get('SystemRoot', '') + '/System32' if os.name == 'nt' else '/deliberately-unavailable',
                   PYTHONPATH='/invalid-python', CMAKE_PREFIX_PATH='/invalid-cmake', ZEPHYR_SDK_INSTALL_DIR='/invalid-sdk')
        with (root / (work.name + '.log')).open('w', encoding='utf-8') as log:
            subprocess.run(list(map(str, command + extra)), env=env, stdout=log, stderr=subprocess.STDOUT, check=True)

    print('Compiling Sofle dongle/relay/portrait/reset offline', flush=True)
    build(store, root / 'consumer João', ['--variant', 'nice_nano_v2_dongle', '--status-sync'])
    first = json.loads((root / 'consumer João/last-build.json').read_text(encoding='utf-8'))
    if first['status'] != 'success' or len(first['artifacts']) != 5:
        raise RuntimeError('managed Sofle build did not produce all five UF2s')
    metadata = json.loads((root / 'offline-reuse.log').read_text(encoding='utf-8').splitlines()[-1])
    workspace = Path(metadata['workspace'])
    for pattern in ['build/**/zephyr/.config', 'build/**/zmapflow-reconnect/central.c']:
        for source in workspace.glob(pattern):
            dest = root / 'effective' / source.relative_to(workspace)
            dest.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(source, dest)
    moved = store
    if not args.skip_move_build:
        moved = root / 'env-moved'
        store.rename(moved)
        print('Portable store moved; compiling Lily58 without another download', flush=True)
        build(moved, root / 'moved João', ['--keyboard', 'lily58'])
        second = json.loads((root / 'moved João/last-build.json').read_text(encoding='utf-8'))
        if second['status'] != 'success' or len(second['artifacts']) != 2:
            raise RuntimeError('moved environment did not produce Lily58 UF2s')
    run([manager, 'list', '--root', moved], root / 'status-before-cleanup.json')
    run([manager, 'clear-cache', '--root', moved], root / 'clear-cache.log')
    # No catalog URL/server is available: clearing caches must preserve tools.
    run([manager, 'install', '--root', moved, '--catalog-sha256', pin], root / 'reuse-after-cleanup.log')
    run([manager, 'list', '--root', moved], root / 'status-after-cleanup.json')
    status = json.loads((root / 'status-after-cleanup.json').read_text(encoding='utf-8'))
    if status['cacheBytes'] != 0 or len(status['components']) != 3:
        raise RuntimeError('cache cleanup removed installed tools or kept caches')
    for kind in ['runtime', 'sdk', 'sources']:
        if requests.count('/' + kind + '.tar.gz') != 1:
            raise RuntimeError('unexpected repeated component download: ' + kind)
    report = {'catalogSha256': pin, 'requests': requests,
              'offlineBuilds': 1 if args.skip_move_build else 2,
              'portableMoveBuild': not args.skip_move_build,
              'componentsRetainedAfterCleanup': len(status['components']),
              'cacheBytesAfterCleanup': status['cacheBytes']}
    (root / 'report.json').write_text(json.dumps(report, indent=2) + '\n', encoding='utf-8')
    print(json.dumps(report, indent=2), flush=True)


if __name__ == '__main__':
    main()
