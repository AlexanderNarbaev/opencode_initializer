#!/usr/bin/env python3
"""Produce a portable corporate trial from a Git revision, without any provider calls."""
import argparse
import gzip
import hashlib
import json
import os
import platform
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
DATA = ROOT / 'deploy/aipdlc/w9'
EXTRA = ROOT / 'deploy/aipdlc/w10'
BUNDLE = 'aipdlc-w10'
ANALYSIS = ('baseline.py', 'test_baseline.py', 'replay.py', 'results.json',
            'before.txt', 'after.txt', 'README.en.md', 'README.ru.md')


def sha(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def git(*args):
    return subprocess.check_output(['git', *args], cwd=ROOT, text=True).strip()


def catalog(dest):
    source = json.loads((ROOT / 'src/data/landscape.json').read_text())
    candidates = json.loads((DATA / 'candidates.json').read_text())['records']
    discovery = json.loads((DATA / 'discovery.json').read_text())['discovery']
    monitor = json.loads((DATA / 'observations.json').read_text())
    if [(r['topic'], r['url']) for r in candidates] != [
            (topic, url) for topic, urls in discovery.items() for url in urls]:
        raise ValueError('candidate review does not match discovery')
    references = [dict(name=s['name'], url=s['url'], area=g['area'], overlap=g['overlap'],
                       trial=g['trial'], initial=s.get('capture_pending', False))
                  for g in source['groups'] for s in g['sources']]
    for row in references + candidates:
        for key in ('source', 'url'):
            if key in row and not re.fullmatch('https://[a-zA-Z0-9.-]+/[^ <>]*', row[key]):
                raise ValueError('invalid public reference')
    payload = dict(references=references, candidates=candidates, monitor=monitor,
                   previous=json.loads((EXTRA / 'previous.json').read_text()))
    js = json.dumps(payload, ensure_ascii=False).replace('<', r'\u003c').replace('>', r'\u003e').replace('&', r'\u0026')
    page = (DATA / 'compare.template').read_text()
    if page.count('/*DATA*/null') != 1:
        raise ValueError('invalid comparison template')
    (dest / 'Compare.html').write_text(page.replace('/*DATA*/null', js))
    shutil.copyfile(ROOT / 'src/data/landscape.json', dest / 'landscape.json')
    for name in ('candidates.json', 'observations.json', 'discovery.json'):
        shutil.copyfile(DATA / name, dest / name)


def populate(dest, revision):
    kit = dest / 'aipdlc-pilot'
    subprocess.run([sys.executable, '-I', '-B', ROOT / 'scripts/aipdlc-pilot.py', 'build', kit], check=True)
    for lang in ('ru', 'en'):
        for page in ('START', 'Checks', 'W9', 'candidates', 'Landscape'):
            name = f'{page}.{lang}.md'
            shutil.copyfile(DATA / name, dest / name)
        shutil.copyfile(ROOT / f'docs/comparison.{lang}.md', dest / f'comparison.{lang}.md')
        for topic, target in (('aipdlc-team', 'Team'), ('aipdlc-context', 'Context'),
                              ('integrations', 'Integrations')):
            text = (ROOT / f'docs/guides/{topic}.{lang}.md').read_text()
            text = text.replace(f'ai-evaluation.{lang}.md', f'Costs.{lang}.md')
            (dest / f'{target}.{lang}.md').write_text(text)
        costs = (ROOT / f'docs/guides/ai-evaluation.{lang}.md').read_text()
        section = '## Review privately' if lang == 'en' else '## Оценка внутри компании'
        notice = ('Run the commands from the extracted aipdlc-pilot directory.' if lang == 'en' else
                  'Выполняйте команды из каталога aipdlc-pilot распакованного комплекта.')
        (dest / f'Costs.{lang}.md').write_text(costs[costs.index(section)+1:].replace('\n\n', '\n\n'+notice+'\n\n', 1))
    shutil.copyfile(ROOT / "LICENSE", dest / "LICENSE")
    catalog(dest)
    shutil.copyfile(EXTRA / 'previous.json', dest / 'previous.json')
    site = (EXTRA / 'site.sh').read_text()
    if site.count('__MANIFEST__') != 1:
        raise ValueError('missing pinned site manifest')
    (dest / 'site.sh').write_text(site.replace('__MANIFEST__', sha(kit / 'SHA256SUMS')))
    (dest / 'analysis').mkdir()
    for name in ANALYSIS:
        shutil.copyfile(DATA / 'analysis' / name, dest / 'analysis' / name)
    shutil.copyfile(DATA / 'start.sh', dest / 'start.sh')
    checks = dest / 'checks'
    (checks / 'tests/ci').mkdir(parents=True)
    shutil.copyfile(DATA / 'handoff.sh', checks / 'handoff.sh')
    for name in ('context.sh', 'release.sh', 'interop.sh', 'interop_exports.py', 'learning.py', 'validate_records.py'):
        shutil.copyfile(ROOT / 'tests/ci' / name, checks / 'tests/ci' / name)
    shutil.copytree(kit / 'contracts', checks / 'contracts')
    shutil.copytree(kit / 'src', checks / 'src')
    proof = json.loads((ROOT / 'knowledge/execution-proof.json').read_text())
    evidence = dict(revision=revision, platform='linux-amd64', binary_sha256=sha(kit / 'aipdlc'),
                    manifest_sha256=sha(kit / 'SHA256SUMS'), external_installations=False,
                    owner_scope=('T-W9-001 through T-W9-006 accepted at 49deb9678c. '
                                 'T-W10-001 through T-W10-006 accepted at b5f0e82387fb. '
                                 'Excludes external sites, production approval, model ranking and ROI.'),
                    host_receipt=proof, readiness=json.loads((ROOT / 'knowledge/readiness.json').read_text()))
    (dest / 'evidence.json').write_text(json.dumps(evidence, ensure_ascii=False, indent=2)+'\n')
    manifest = ''.join(f'{sha(p)}  {p.relative_to(dest)}\n' for p in sorted(dest.rglob('*')) if p.is_file())
    (dest / 'CONTENTS.sha256').write_text(manifest)
    print('Binary', evidence['binary_sha256'])
    print('C1 kit', evidence['manifest_sha256'])


def archive(directory, target):
    # Normalize ordering, timestamps, ownership and permissions across runner accounts.
    with target.open('xb') as raw, gzip.GzipFile(filename='', fileobj=raw, mode='wb', mtime=0) as compressed:
        with tarfile.open(fileobj=compressed, mode='w', format=tarfile.GNU_FORMAT) as tar:
            for path in [directory, *sorted(directory.rglob('*'))]:
                name = path.relative_to(directory.parent).as_posix()
                info = tarfile.TarInfo(name)
                if path.is_dir():
                    info.type, info.mode = tarfile.DIRTYPE, 0o700
                    tar.addfile(info)
                else:
                    info.mode = 0o700 if path.name in ('aipdlc', 'worker', 'pilot.py') or path.suffix == '.sh' else 0o600
                    info.size = path.stat().st_size
                    with path.open('rb') as stream:
                        tar.addfile(info, stream)


def instructions(output, revision, digest):
    for lang in ('ru', 'en'):
        ru = lang == 'ru'
        intro = ('Сверьте ревизию и SHA-256 с независимым протоколом сборки или журналом задания pilot. При расхождении остановитесь. '
                 'Перенесите всю папку по правилам компании. На Linux x86-64 откройте терминал в этой папке. '
                 'Используйте обычную учётную запись и пустую папку для распаковки. '
                 'Нужны Bash, Git, tar, gzip, sha256sum, Python 3.10+, prlimit, объединённый /usr, '
                 'Bubblewrap с --disable-userns и доступные пространства имён пользователей.' if ru else
                 'Check the revision and SHA-256 against the independent build record or trusted pilot job log. Stop on mismatch. '
                 'Transfer this entire directory as permitted by your organization. Open a terminal here on '
                 'Linux x86-64. Use a standard account and a fresh extraction directory. '
                 'Requires Bash, Git, tar, gzip, sha256sum, Python 3.10+, prlimit, merged /usr, '
                 'Bubblewrap with --disable-userns and enabled user namespaces.')
        after = ('Ожидайте `ready / awaiting_approval`. Откройте `START.ru.md` и `Compare.html` в папке '
                 '`aipdlc-w10`. Для первого запуска сеть, ключи и сборка не нужны. Оставьте протоколы внутри компании.'
                 if ru else 'Expect `ready / awaiting_approval`. See `START.en.md` and `Compare.html` in '
                 '`aipdlc-w10`. No network, credentials or compilation needed for the example. Keep site records internal.')
        text = (f'# AIPDLC W10 · Linux x86-64\n\nGit `{revision}`\n\nSHA-256 `{digest}`\n\n{intro}\n\n'
                f'```bash\ntest ! -e aipdlc-w10 &&\nsha256sum -c {output.name}.sha256 &&\n'
                f'tar -xzf {output.name} &&\ncd aipdlc-w10 &&\nbash start.sh\n```\n\n{after}\n')
        (output.parent / f'README.{lang}.md').write_text(text)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('destination', type=Path, help='new directory outside the checkout')
    parser.add_argument('--zip', action='store_true', help='also build a portable release ZIP with both guides')
    parser.add_argument('--preview', action='store_true', help='allow local edits and mark the result as a preview')
    args = parser.parse_args()
    os.umask(0o077)
    dest = args.destination.resolve()
    if dest.is_relative_to(ROOT) or dest.exists():
        raise SystemExit('Choose a new destination outside the source tree')
    if platform.system() != 'Linux' or platform.machine() != 'x86_64':
        raise SystemExit('A Linux x86-64 build host is required')
    revision = 'preview' if args.preview else git('rev-parse', 'HEAD')
    if not args.preview:
        if git('status', '--porcelain', '--ignore-submodules=all'):
            raise SystemExit('Build a published package from a clean checkout')
        subprocess.run(['bash', 'scripts/check-aipdlc-evidence.sh'], cwd=ROOT, check=True)
    with tempfile.TemporaryDirectory() as tmp:
        folder = Path(tmp) / BUNDLE
        folder.mkdir()
        populate(folder, revision)
        if not args.preview and (git('rev-parse', 'HEAD') != revision or
                                 git('status', '--porcelain', '--ignore-submodules=all')):
            raise SystemExit('Checkout changed while building')
        dest.mkdir()
        output = dest / f'{BUNDLE}-{revision[:12]}-linux-amd64.tar.gz'
        archive(folder, output)
        (dest / (output.name+'.sha256')).write_text(f'{sha(output)}  {output.name}\n')
        instructions(output, revision, sha(output))
        if args.zip:
            zipped = dest / f'{BUNDLE}-linux-amd64.zip'
            with zipfile.ZipFile(zipped, 'x', compression=zipfile.ZIP_STORED) as zf:
                for name in ('README.en.md', 'README.ru.md', output.name, output.name+'.sha256'):
                    zf.writestr(zipfile.ZipInfo(name), (dest / name).read_bytes())
            (dest / (zipped.name+'.sha256')).write_text(f'{sha(zipped)}  {zipped.name}\n')
            print(revision, sha(zipped), zipped.name)
        print(revision, sha(output), output.name)


if __name__ == '__main__':
    main()
