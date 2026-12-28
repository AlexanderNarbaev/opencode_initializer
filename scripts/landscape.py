#!/usr/bin/env python3
"""Render the reviewed comparison and flag source drift without rewriting editorial claims."""
import argparse
import concurrent.futures
from datetime import date
import hashlib
import html
import json
from pathlib import Path
import re
import urllib.parse
import urllib.request

ROOT = Path(__file__).resolve().parents[1]
CATALOG = json.loads((ROOT / 'src/data/landscape.json').read_text())
INTRO = [
    ('Where AIPDLC fits', 'Start with a problem your team can reproduce. If the bottleneck is setting up '
     'a workstation, try the installer on its own. If it is deciding whether a change is safe to release, '
     'follow one requirement through verification, approval, deployment and rollback. Keep existing tools '
     'when they already answer the question.'),
    ('Где полезен AIPDLC', 'Начните с проблемы, которую команда может воспроизвести. Если время уходит на '
     'настройку рабочего места, попробуйте отдельно установщик. Если трудно решить, можно ли выпускать изменение, '
     'проследите одно требование от проверки и согласования до развёртывания и отката. Сохраните действующие '
     'инструменты там, где они уже решают задачу.')]
NOTES = [
    'In this project AIPDLC means Adaptive AI-native Engineering Lifecycle Platform. Its project registry connects '
    'a requirement, an execution attempt, the verifier’s result and a human decision. On a failed release, '
    'look for the deployed version, the incident and the rollback in that same history. '
    'AI-Disrupt PDLC and AWS AI-DLC are separate initiatives. The trials below are proposals. '
    'A listing establishes neither interoperability nor a performance ranking.',
    'В этом проекте AIPDLC означает Adaptive AI-native Engineering Lifecycle Platform. Реестр проекта связывает '
    'требование, попытку исполнения, результат проверки и решение человека. При сбое выпуска в той же истории '
    'можно проследить установленную версию, инцидент и откат. AI-Disrupt PDLC и AWS AI-DLC — самостоятельные '
    'инициативы. Ниже предложены эксперименты. Готовность интеграции и преимущество одного решения над другим '
    'нужно проверять отдельно.']


def render(i):
    title, intro = INTRO[i]
    lines = ['# ' + title, '', intro, '', ['Catalog reviewed on ', 'Каталог проверен '][i] +
             CATALOG['reviewed'] + '. ' + NOTES[i], '',
             ['| Need | Official sources | Overlap | Trial |', '| Задача | Официальные источники | Пересечение | Что проверить |'][i],
             '|---|---|---|---|']
    for g in CATALOG['groups']:
        sources = ', '.join(f"[{s['name']}]({s['url']})" for s in g['sources'])
        lines.append('| ' + ' | '.join([g['area'][i], sources, g['overlap'][i], g['trial'][i]]) + ' |')
    if CATALOG['pending']:
        lines += ['', ['## Pending source review', '## Ожидают проверки источника'][i], '']
        for s in CATALOG['pending']:
            lines.append(f"- [{s['name']}]({s['url']}) ({s['reason']})")
    lines += ['', ['## Monitoring', '## Наблюдение за изменениями'][i], '']
    pending = [s['name'] for group in CATALOG['groups'] for s in group['sources'] if s.get('capture_pending')]
    if pending:
        lines += [['Reviewed manually. First metadata capture awaits confirmation for ',
                   'Проверены вручную. Первая автоматическая сверка ещё нужна для следующих источников — '][i] +
                  ', '.join(pending) + '.', '']
    lines += [[
        'The weekly report flags changes to page titles, descriptions and headings, new candidate repositories and unavailable pages. '
        'A matching title and headings can miss changes to the body. A maintainer checks the actual page, '
        'then copies the observed `title_sha256` and `headings_sha256` into `src/data/landscape.json`, removes '
        '`capture_pending` if present and regenerates both pages. '
        'Use the following commands from the repository root. Only the last command accesses the network.',
        'Еженедельный отчёт отмечает изменения названий страниц, описаний и заголовков, новые репозитории и недоступные страницы. '
        'Даже при совпадении заголовков текст может измениться. Сопровождающий проверяет саму страницу, '
        'переносит `title_sha256` и `headings_sha256` из отчёта в `src/data/landscape.json`, удаляет '
        '`capture_pending` при наличии и обновляет обе страницы. Запускайте команды '
        'из корня репозитория. Сеть использует только последняя команда.'][i],
        '', '```bash', 'python3 scripts/landscape.py --render', 'python3 scripts/landscape.py --check',
        'python3 scripts/landscape.py --observe', '```', '']
    return '\n'.join(lines)


def fetch(url):
    if urllib.parse.urlsplit(url).scheme != 'https':
        raise ValueError('expected HTTPS')
    request = urllib.request.Request(url, headers={'User-Agent': 'AIPDLC-source-review/1.0'})
    with urllib.request.urlopen(request, timeout=12) as response:
        if urllib.parse.urlsplit(response.geturl()).scheme != 'https':
            raise ValueError('unexpected redirect')
        return response.read(2_000_000).decode('utf-8', errors='replace')


def heading_digest(page):
    # Ignore scripts, markup, whitespace and dynamic layout identifiers.
    text = re.sub(r'<(script|style)\b[^>]*>.*?</\1>', '', page, flags=re.I | re.S)
    parts = re.findall(r'<h[12]\b[^>]*>(.*?)</h[12]>', text, re.I | re.S)
    parts.extend(re.findall(r'<meta[^>]*(?:name="description"|property="og:description")[^>]*content="([^"]+)"',
                            text, re.I))
    headings = [' '.join(html.unescape(re.sub(r'<[^>]+>', ' ', part)).split()) for part in parts]
    return hashlib.sha256(json.dumps(headings).encode()).hexdigest() if any(headings) else None


def check_source(source):
    try:
        page = fetch(source['url'])
        title = re.search(r'<title[^>]*>([^<]+)', page, re.I)
        if not title:
            raise ValueError('missing title')
        digest = hashlib.sha256(' '.join(html.unescape(title[1]).split()).encode()).hexdigest()
        headings = heading_digest(page)
        changed = digest != source.get('title_sha256') or headings != source.get('headings_sha256')
        result = dict(name=source['name'], url=source['url'], status='review' if changed else 'unchanged',
                      title_sha256=digest, headings_sha256=headings)
        if source.get('capture_pending'):
            result.update(status='review', reason='initial_capture')
        return result
    except (ValueError, OSError) as e:
        return dict(name=source['name'], url=source['url'], status='unavailable', error=type(e).__name__)


def is_digest(value):
    return isinstance(value, str) and bool(re.fullmatch('[0-9a-f]{64}', value))


def validate_catalog(catalog):
    date.fromisoformat(catalog['reviewed'])
    groups = catalog['groups']
    if not groups:
        raise SystemExit('missing groups')
    for group in groups:
        for key in ('area', 'overlap', 'trial'):
            pair = group.get(key)
            if not isinstance(pair, list) or len(pair) != 2 or not all(
                    isinstance(v, str) and v.strip() for v in pair):
                raise SystemExit('each comparison needs both languages')
        if not group.get('sources'):
            raise SystemExit('empty group')
    sources = [s for g in groups for s in g['sources']]
    names, urls = set(), set()
    for s in sources + catalog['pending']:
        name = s.get('name', '').strip().casefold()
        url = s.get('url', '').rstrip('/')
        parts = urllib.parse.urlsplit(url)
        identity = (parts.netloc.lower(), parts.path, parts.query)
        if not name or name in names or identity in urls:
            raise SystemExit('missing or duplicate source')
        if parts.scheme != 'https' or not parts.hostname or parts.username is not None:
            raise SystemExit('expected a public HTTPS source')
        names.add(name)
        urls.add(identity)
    if any(not isinstance(s.get('reason'), str) or not s['reason'].strip() for s in catalog['pending']):
        raise SystemExit('pending sources require a reason')
    for s in sources:
        if s.get('capture_pending') is True and not {'title_sha256', 'headings_sha256'}.intersection(s):
            continue
        if ('capture_pending' in s or 'headings_sha256' not in s or
                not is_digest(s.get('title_sha256')) or
                s['headings_sha256'] is not None and not is_digest(s['headings_sha256'])):
            raise SystemExit('expected a reviewed fingerprint or an explicit first capture')
    return sources


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group(required=True)
    for mode in ('observe', 'check', 'render'):
        action.add_argument('--' + mode, action='store_true')
    args = parser.parse_args()
    sources = validate_catalog(CATALOG)
    for i, lang in enumerate(('en', 'ru')):
        page = ROOT / f'docs/comparison.{lang}.md'
        if args.render:
            page.write_text(render(i))
        elif page.read_text() != render(i):
            raise SystemExit('comparison drift, run scripts/landscape.py --render')
    if not args.observe:
        print('PASS: bilingual comparison and reviewed sources')
        return
    with concurrent.futures.ThreadPoolExecutor(max_workers=4) as pool:
        rows = list(pool.map(check_source, sources + CATALOG['pending']))
    result = dict(date=date.today().isoformat(), observations=rows, discovery={})
    known = {s['url'].lower().rstrip('/') for s in sources + CATALOG['pending']}
    for topic in ('coding-agent', 'developer-environment', 'spec-driven-development', 'internal-developer-platform'):
        try:
            url = f'https://api.github.com/search/repositories?q=topic:{topic}+archived:false&sort=updated&per_page=10'
            repos = json.loads(fetch(url))['items']
            result['discovery'][topic] = [r['html_url'] for r in repos if r['html_url'].lower() not in known]
        except (OSError, ValueError, KeyError) as e:
            result['discovery'][topic] = dict(error=type(e).__name__)
    print(json.dumps(result, indent=2))


if __name__ == '__main__':
    main()
