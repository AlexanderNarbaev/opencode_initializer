"""Exercise the offline review with a clean Chrome profile, then assess its JSON in the CLI."""
import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path


def verify_browser(kit, width):
    browser = shutil.which('google-chrome') or shutil.which('chromium')
    if not browser:
        raise RuntimeError('Install Chrome or Chromium for the offline review test')
    page = (kit / 'Review.html').read_text()
    assert "connect-src 'none'" in page and 'https://' not in page.split('<script id="sample"')[0]
    driver = Path(__file__).with_name('review-browser.mjs')
    with tempfile.TemporaryDirectory() as root:
        work = Path(root)
        proc = subprocess.run(['node', driver, browser, kit.resolve(), work, str(width)],
                              timeout=45, text=True, stdout=subprocess.PIPE, check=True)
        results = json.loads(proc.stdout)
        assert results['testVerdict'] == 'PASS', results['testVerdict']
        cli = [sys.executable, '-I', kit / 'scripts/aipdlc-value.py']
        assert json.loads(results['blank']) == json.loads(subprocess.check_output([*cli, '--template']))
        saved = work / 'review.json'
        saved.write_text(results['reviewed'])
        report = json.loads(subprocess.check_output([*cli, '--review', saved]))
        assert report['matched_cases'] and report['currency'] == 'EUR'
        assert sorted(g['cost_per_accepted'] for g in report['groups']) == [5, 5, 5, 7.5]
        assert {g['decision'] for g in report['groups']} == {'do not expand', 'review expansion'}


if __name__ == '__main__':
    for width in (1200, 390):
        verify_browser(Path(sys.argv[1]), width)
    print('PASS: offline review identity, browser export and CLI parity')
