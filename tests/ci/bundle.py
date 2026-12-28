"""Exercise the exact quick start and offline tools in an extracted distribution."""
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
PYTHON = [sys.executable, '-I', '-B']


def exercise(directory):
    binary = directory / 'aipdlc-pilot/aipdlc'
    evidence = json.loads((directory / 'evidence.json').read_text())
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
    page = directory / 'Compare.html'
    page.write_text('damaged')
    result = subprocess.run(['bash', 'start.sh'], cwd=directory, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    assert result.returncode != 0 and b'Compare.html' in result.stdout, 'damaged distribution accepted'


def check(archive):
    with tempfile.TemporaryDirectory() as work:
        target = Path(work).resolve()
        subprocess.run(['sha256sum', '-c', archive.name + '.sha256'], cwd=archive.parent, check=True)
        subprocess.run(['tar', '-xzf', archive, '-C', target], check=True)
        evidence = json.loads((target / 'aipdlc-w9/evidence.json').read_text())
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
        exercise(target / 'aipdlc-w9')
    print('PASS: verified distribution, bilingual start, offline browser, baseline and damage controls')


if __name__ == '__main__':
    if len(sys.argv) > 1:
        check(Path(sys.argv[1]).resolve(strict=True))
    else:
        with tempfile.TemporaryDirectory() as work:
            subprocess.run([*PYTHON, ROOT / 'scripts/aipdlc-bundle.py', Path(work) / 'dist', '--preview'], check=True)
            check(next((Path(work) / 'dist').glob('*.tar.gz')))
