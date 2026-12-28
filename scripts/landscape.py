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
    'The sources describe products, protocols and methods with overlapping roles. The last column proposes '
    'a joint trial. A listing does not imply a working connector or a measured ranking. The inventory is open-ended.',
    'В таблице собраны продукты, протоколы и методы со смежными функциями. Последний столбец предлагает совместное '
    'испытание. Наличие строки не подтверждает готовый адаптер или место в рейтинге. Каталог можно дополнять.']


def render(i):
    title, intro = INTRO[i]
    lines = ['# ' + title, '', intro, '', ['Sources reviewed on ', 'Источники проверены '][i] +
             CATALOG['reviewed'] + '. ' + NOTES[i], '',
             ['| Need | Official sources | Overlap | Trial |', '| Задача | Официальные источники | Пересечение | Что проверить |'][i],
             '|---|---|---|---|']
    for g in CATALOG['groups']:
        sources = ', '.join(f"[{s['name']}]({s['url']})" for s in g['sources'])
        lines.append('| ' + ' | '.join([g['area'][i], sources, g['overlap'][i], g['trial'][i]]) + ' |')
    lines += ['', ['## Pending source review', '## Ожидают проверки источника'][i], '']
    for s in CATALOG['pending']:
        lines.append(f"- [{s['name']}]({s['url']}) ({s['reason']})")
    lines += ['', [
        'The weekly report flags changes to page titles, descriptions and headings, new candidate repositories and unavailable pages. '
        'A maintainer reviews the source, records the proposed experiment and regenerates both pages. '
        'Use the following commands from the repository root. Only the last command accesses the network.',
        'Еженедельный отчёт отмечает изменения названий страниц, описаний и заголовков, новые репозитории и недоступные страницы. '
        'Сопровождающий проверяет источник, описывает эксперимент и обновляет обе страницы. Запускайте команды '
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
        return dict(name=source['name'], url=source['url'], status='review' if changed else 'unchanged',
                    title_sha256=digest, headings_sha256=headings)
    except (ValueError, OSError) as e:
        return dict(name=source['name'], url=source['url'], status='unavailable', error=type(e).__name__)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    action = parser.add_mutually_exclusive_group(required=True)
    for mode in ('observe', 'check', 'render'):
        action.add_argument('--' + mode, action='store_true')
    args = parser.parse_args()
    date.fromisoformat(CATALOG['reviewed'])
    sources = [s for g in CATALOG['groups'] for s in g['sources']]
    if not sources or len({s['name'] for s in sources}) != len(sources):
        raise SystemExit('missing or duplicate source')
    for s in sources:
        if (not s['url'].startswith('https://') or not re.fullmatch('[0-9a-f]{64}', s['title_sha256'])
                or s['headings_sha256'] is not None and not re.fullmatch('[0-9a-f]{64}', s['headings_sha256'])):
            raise SystemExit('missing HTTPS source or digest')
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
    known = {s['url'].lower().rstrip('/') for s in sources}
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
