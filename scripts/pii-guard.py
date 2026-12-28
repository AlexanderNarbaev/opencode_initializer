#!/usr/bin/env python3
# scripts/pii-guard.py — PII Sanitizer: 9 detectors, stdin→stdout redaction
# Used by: 45-pii-guard.sh (_pii_scan), 42-hooks.sh (pre-LLM-request gate), 24-websearch.sh (MCP sanitizer)
# Exit: 0 if no PII found, 1 if PII detected (gate usage)
# v3.0.0

import re
import sys
import json


# ── 9 PII detectors ─────────────────────────────────────────────────────────
PATTERNS = [
    # 1. Email
    (r'[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}', 'email'),
    # 2. Russian phone (+7 or 8)
    (r'(?:\+7|8)[\s-]?\(?\d{3}\)?[\s-]?\d{3}[\s-]?\d{2}[\s-]?\d{2}', 'phone_ru'),
    # 3. International phone (generic)
    (r'\+\d{1,3}[\s-]?\d{2,4}[\s-]?\d{3,4}[\s-]?\d{3,4}', 'phone_int'),
    # 4. INN (Russian tax ID: 10 or 12 digits)
    (r'\b\d{10}\b|\b\d{12}\b', 'inn'),
    # 5. SNILS (XXX-XXX-XXX XX or XXXXXXXXXXX)
    (r'\d{3}[\s-]?\d{3}[\s-]?\d{3}[\s-]?\d{2}', 'snils'),
    # 6. Russian passport (XX XX XXXXXX)
    (r'\d{2}\s?\d{2}\s?\d{6}', 'passport_ru'),
    # 7. Credit card (Luhn-validatable 13-19 digits with separator groups)
    (r'\b(?:\d{4}[\s-]?){3}\d{4}\b|\b\d{13,19}\b', 'credit_card'),
    # 8. IP address (IPv4)
    (r'\b(?:(?:25[0-5]|2[0-4]\d|1\d{2}|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d{2}|[1-9]?\d)\b', 'ip_address'),
    # 9. API key leak (common prefixes: sk-, api-, key-, token, Bearer)
    (r'(?:sk-[a-zA-Z0-9]{20,}|api[_-]?key[=:]\s*["\']?[a-zA-Z0-9_-]{20,}["\']?|Bearer\s+[a-zA-Z0-9._-]{20,}|token[=:]\s*["\']?[a-zA-Z0-9_-]{20,}["\']?)', 'api_key'),
]


def pii_scan(text: str) -> tuple:
    """
    Scan text for PII patterns.
    Returns: (redacted_text, found_count, details)
    """
    found = []
    redacted = text

    for pattern, ptype in PATTERNS:
        redacted, count = re.subn(pattern, f'[REDACTED:{ptype}]', redacted, flags=re.IGNORECASE)
        if count:
            found.append({'type': ptype, 'count': count})

    return redacted, sum(f['count'] for f in found), found


def sanitize(value, details):
    if isinstance(value, str):
        cleaned, _, hits = pii_scan(value)
        details.extend(hits)
        return cleaned
    if isinstance(value, list):
        return [sanitize(item, details) for item in value]
    if isinstance(value, dict):
        result = {}
        for key, item in value.items():
            name = sanitize(key, details)
            # Preserve separate values when two keys match the same detector.
            unique = name
            index = 1
            while unique in result:
                index += 1
                unique = f'{name}_{index}'
            result[unique] = sanitize(item, details)
        return result
    if isinstance(value, int) or isinstance(value, float):
        cleaned, count, hits = pii_scan(str(value))
        details.extend(hits)
        if count:
            return cleaned
    return value


def main():
    # Read from stdin
    raw = sys.stdin.read()

    if not raw.strip():
        print(json.dumps({'status': 'empty', 'pii_found': 0, 'redacted': ''}))
        sys.exit(0)

    try:
        data = json.loads(raw)
    except ValueError:
        data = raw
    details = []
    redacted = sanitize(data if isinstance(data, (dict, list, str)) else raw, details)
    total = sum(d['count'] for d in details)
    result = {'status': 'sanitized' if total else 'clean', 'pii_found': total,
              'details': details[:20], 'redacted': redacted}

    print(json.dumps(result, ensure_ascii=False))

    # Exit code: 1 if PII found (gate usage), 0 if clean
    sys.exit(1 if result['pii_found'] > 0 else 0)


if __name__ == '__main__':
    main()
