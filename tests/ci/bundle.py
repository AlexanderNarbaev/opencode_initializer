"""Exercise the exact quick start and offline tools in an extracted distribution."""
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
import zipfile

ROOT = Path(__file__).resolve().parents[2]
PYTHON = [sys.executable, '-I', '-B']


def exercise(directory):
    binary = directory / 'aipdlc-pilot/aipdlc'
    evidence = json.loads((directory / 'evidence.json').read_text())
    assert "T-W10-001 through T-W10-006" in evidence["owner_scope"] and "b5f0e82387fb" in evidence["owner_scope"]
    assert evidence['binary_sha256'] == hashlib.sha256(binary.read_bytes()).hexdigest()
    assert evidence['manifest_sha256'] == hashlib.sha256((binary.parent / 'SHA256SUMS').read_bytes()).hexdigest()
    for page in directory.rglob('*.md'):
        for link in re.findall(r'\]\(([^)]+)\)', page.read_text()):
            if link.startswith(('https://', '#')):
                continue
            target = (page.parent / link.split('#')[0]).resolve()
            assert target.is_relative_to(directory) and target.is_file(), (page.name, link)
    commands = [re.findall(r'^\x60{3}bash\n(.*?)^\x60{3}', (directory / f'START.{lang}.md').read_text(), re.M | re.S)
                for lang in ('en', 'ru')]
    assert commands[0] == commands[1] and commands[0]
    subprocess.run(['sha256sum', '--quiet', '-c', 'CONTENTS.sha256'], cwd=directory, check=True)
    subprocess.run(['bash', '-euc', commands[0][0]], cwd=directory, check=True, timeout=120, stdout=subprocess.DEVNULL)
    trial = binary.parent / 'trial'
    assert (trial / 'result.txt').read_text().strip() == 'ready'
    assert json.loads((trial / 'knowledge/tasks.jsonl').read_text())['status'] == 'awaiting_approval'
    subprocess.run([*PYTHON, directory / 'analysis/test_baseline.py', binary.parent], check=True, timeout=45)
    browser = shutil.which('google-chrome') or shutil.which('chromium')
    if not browser:
        raise SystemExit('Chrome or Chromium required for offline catalog controls')
    for width in (390, 1366):
        with tempfile.TemporaryDirectory() as tmp:
            cmd = ['node', ROOT / 'tests/ci/review-browser.mjs', browser, directory, tmp, str(width), 'compare']
            assert json.loads(subprocess.check_output(cmd, timeout=45))['width'] == width
    env = dict(os.environ, AIPDLC_ROOT=str(trial), ISOLATED_CIRCUIT='true')
    status = json.loads(subprocess.check_output([binary, 'status', '--json'], env=env))
    assert status['mode'] == 'standalone' and status['registry'] == 'local working copy'
    assert isinstance(status['disabled_sources'], list)
    assert (directory / 'checks/tests/ci/learning.py').is_file()
    print('PASS: standalone status reports local registry and disabled sources')
    template = json.loads(subprocess.check_output([binary, 'outcomes', '--template'], env=env))
    assert template['cases'][0]['task'] == 'T-PILOT'
    assert json.loads(subprocess.check_output([binary, 'outcomes', '--json'], env=env))['impact'] is None
    assert (directory/'checks/tests/ci/interop_exports.py').is_file()
    assert (binary.parent/'tests/ci/team_load.py').is_file()
    script = directory/'site.sh'
    with tempfile.TemporaryDirectory(prefix='site test ') as private:
        env = dict(os.environ, HOME=private, C1_PYTHON='/nonexistent/python')
        failed = subprocess.run(['bash', script], env=env, capture_output=True, timeout=15)
        assert failed.returncode and not list(Path(private).iterdir())
        for py in (sys.executable, '/usr/bin/python3'):
            if subprocess.run([py,'-I','-B','-c','import jsonschema'],capture_output=True).returncode==0:
                env['C1_PYTHON']=py
                break
        output = subprocess.check_output(['bash', script], env=env, timeout=120, stderr=subprocess.STDOUT)
        assert output.count(b'PASS: C1 local execution') == 2
        folders = list(Path(private).glob('w10-c1.*/records'))
        assert len(folders)==1 and folders[0].stat().st_mode & 0o077 == 0
        assert not (directory/'records').exists()
    print('PASS: private C1, assessment worksheet and offline comparison history')
    page = directory / 'Compare.html'
    page.write_text('damaged')
    result = subprocess.run(['bash', 'start.sh'], cwd=directory, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    assert result.returncode != 0 and b'Compare.html' in result.stdout, 'damaged distribution accepted'


def check(archive):
    with tempfile.TemporaryDirectory() as work:
        target = Path(work).resolve()
        subprocess.run(['sha256sum', '-c', archive.name + '.sha256'], cwd=archive.parent, check=True)
        subprocess.run(['tar', '-xzf', archive, '-C', target], check=True)
        evidence = json.loads((target / 'aipdlc-w10/evidence.json').read_text())
        commands = []
        for lang in ('en', 'ru'):
            text = (archive.parent / f'README.{lang}.md').read_text()
            assert evidence['revision'] in text and hashlib.sha256(archive.read_bytes()).hexdigest() in text
            commands.append(text.split('```bash\n')[1].split('```')[0])
        assert commands[0] == commands[1]
        with tempfile.TemporaryDirectory() as clean:
            for name in (archive.name, archive.name+'.sha256'):
                shutil.copyfile(archive.parent / name, Path(clean) / name)
            output = subprocess.check_output(['bash', '-euc', commands[0]], cwd=clean, timeout=120)
            assert b'ready / awaiting_approval' in output
        exercise(target / 'aipdlc-w10')
    print('PASS: verified distribution, bilingual start, offline browser, baseline and damage controls')


if __name__ == '__main__':
    if len(sys.argv) > 1:
        check(Path(sys.argv[1]).resolve(strict=True))
    else:
        with tempfile.TemporaryDirectory() as work:
            subprocess.run([*PYTHON, ROOT / 'scripts/aipdlc-bundle.py', Path(work) / 'dist', '--preview', '--zip'], check=True)
            folder = Path(work) / 'dist'
            zip_path = folder / 'aipdlc-w10-linux-amd64.zip'
            subprocess.run(['sha256sum', '-c', zip_path.name + '.sha256'], cwd=folder, check=True)
            with zipfile.ZipFile(zip_path) as archive:
                tar = next(folder.glob('*.tar.gz')).name
                assert sorted(archive.namelist()) == sorted(['README.ru.md', 'README.en.md', tar, tar+'.sha256'])
                for name in archive.namelist():
                    assert archive.read(name) == (folder / name).read_bytes()
                archive.extractall(Path(work) / 'from-zip')
            check(Path(work) / 'from-zip' / tar)
