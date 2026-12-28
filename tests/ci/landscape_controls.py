"""Exercise editorial validation and offline drift signals with fixed public examples."""
from copy import deepcopy
import json
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / 'scripts/landscape.py'
library = runpy.run_path(str(SCRIPT))
catalog = library['CATALOG']


def exercise(data, should_pass):
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        for folder in ('src/data', 'scripts', 'docs'):
            (root / folder).mkdir(parents=True)
        path = root / 'scripts/landscape.py'
        path.write_bytes(SCRIPT.read_bytes())
        (root / 'src/data/landscape.json').write_text(json.dumps(data))
        result = subprocess.run([sys.executable, '-I', str(path), '--render'], capture_output=True, timeout=15)
        if result.returncode != (0 if should_pass else 1) or b'Traceback' in result.stderr:
            raise SystemExit(f'unexpected catalog decision ({result.returncode}): {result.stderr[:160]}')
        if should_pass:
            subprocess.run([sys.executable, '-I', str(path), '--check'], check=True, timeout=15)
            for lang in ['ru', 'en']:
                text = (root / f'docs/comparison.{lang}.md').read_text()
                if text.count('https://example.org/agent') != 1 or 'HTTPS timeout' in text:
                    raise SystemExit('incomplete reviewed source')


bad = deepcopy(catalog)
first = bad['groups'][0]['sources'][0]
bad['pending'].append(dict(name='duplicate', url=first['url'].rstrip('/')+'/', reason='pending'))
exercise(bad, False)
bad = deepcopy(catalog)
bad['groups'][0]['trial'][1] = ' '
exercise(bad, False)
bad = deepcopy(catalog)
bad['pending'].append(dict(name='candidate', url='http://example.org/tool', reason='pending'))
exercise(bad, False)
bad = deepcopy(catalog)
bad['groups'][0]['sources'][0].update(capture_pending=True, title_sha256='0' * 64)
exercise(bad, False)
bad = deepcopy(catalog)
bad['groups'][0]['sources'][0] = dict(name='Type', url='https://example.org/type',
                                      title_sha256=10**63, headings_sha256=None)
exercise(bad, False)
bad = deepcopy(catalog)
bad['pending'].append(dict(name='candidate', url='https://example.org/pending'))
exercise(bad, False)
good = deepcopy(catalog)
good['pending'] = []
source = dict(name='Uncaptured', url='https://example.org/agent', capture_pending=True)
good['groups'][0]['sources'].append(source)
exercise(good, True)

# Supply a fixed page in place of transport. Test the decisions made by the actual observer.
check = library['check_source']
page = '<title>A</title><h1>Product</h1><h2>Stable</h2>'
check.__globals__['fetch'] = lambda url: page
fresh = check(source)
if fresh.get('status') != 'review' or fresh.get('reason') != 'initial_capture':
    raise SystemExit('a new capture bypassed review')
baseline = {k: fresh[k] for k in ('name', 'url', 'title_sha256', 'headings_sha256')}
if check(baseline)['status'] != 'unchanged':
    raise SystemExit('identical metadata did not match')
page = page.replace('Stable', 'Archived')
if check(baseline)['status'] != 'review':
    raise SystemExit('a changed heading was lost')
page = '<html></html>'
if check(baseline)['status'] != 'unavailable':
    raise SystemExit('a blank response matched a known page')
print('PASS: monitored sources, duplicate URLs, manual capture and metadata drift')
