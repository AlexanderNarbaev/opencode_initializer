# Работа с AIPDLC

## Автономный пример

Откройте новый сеанс Bash в корне проекта. Понадобятся Linux с объединённым
`/usr`, Go, Git, Python, `prlimit` и Bubblewrap с поддержкой `--disable-userns`.
Система должна разрешать непривилегированные пространства имён пользователей.
Пример создаёт временный Git-репозиторий и отдельный локальный сценарий
исполнения. Доступ к провайдеру и внешнему Git-сервису не нужен.

```bash
set -eu
cli="$PWD/dev.sh"
scratch="$(mktemp -d)"
export AIPDLC_ROOT="$scratch/project" AIPDLC_HARNESS="$scratch/worker"
unset AIPDLC_EXECUTION_POLICY
mkdir -p "$AIPDLC_ROOT/knowledge" "$AIPDLC_ROOT/scripts"
cp -R contracts "$AIPDLC_ROOT/"
(
  cd "$AIPDLC_ROOT"
  git init -qb main
  git config user.name "Local example"
  git config user.email "example@example.invalid"
  printf 'knowledge/\n' > .gitignore
  printf '%s\n' '#!/bin/bash' 'test "$(cat result.txt)" = answer && echo verified' > scripts/check.sh
  chmod +x scripts/check.sh
  git add .
  git commit -qm seed
)
printf '%s\n' '#!/bin/bash' 'echo answer > result.txt' > "$AIPDLC_HARNESS"
chmod 700 "$AIPDLC_HARNESS"
aipdlc_demo() { bash "$cli" aipdlc "$@"; }
aipdlc_demo requirement add Report --by owner --criterion "Correct answer" --check scripts/check.sh --expected verified
aipdlc_demo task add Report --id T-DEMO --requirement REQ-001 --artifacts result.txt
aipdlc_demo plan
aipdlc_demo cycle --task T-DEMO
cat "$AIPDLC_ROOT/result.txt" "$AIPDLC_ROOT/knowledge/verdicts.jsonl"
```

Проверьте результат. Только человек, который принял работу, выполняет следующие
команды. Пример создаёт ветку и коммит локально.

```bash
aipdlc_demo approve --task T-DEMO --by reviewer
aipdlc_demo pr --task T-DEMO --open=false
```

Чтобы вернуть работу на доработку, до приёмки выполните
`aipdlc_demo approve --task T-DEMO --by reviewer --refuse --reason retry`.
Сохраните доказательства. Следующая попытка получит собственный идентификатор.
После успешных проверок изменения попадают в рабочее дерево. Для завершения
задачи и подготовки PR требуется решение человека.

## Политика владельца и выбор по измерениям

Без политики владельца исполнитель работает автономно. Укажите путь
к автономной программе в `AIPDLC_HARNESS`. По умолчанию вызывается `dsh`.
В песочнице разрешены отдельные инструменты, в том числе Bash и Python.
Если программе нужен Node или домашняя конфигурация, её потребуется
адаптировать. Размер временного рабочего места ограничен. Лимиты времени
процессора, адресного пространства и файлов действуют на уровне процесса.
Суммарный расход группы через cgroups не измеряется.

В `AIPDLC_EXECUTION_POLICY` задайте абсолютный путь к файлу владельца вне
репозитория с правами 0600. Подставьте пути и пределы для своего проекта.
Исполняемые файлы также должны лежать вне проекта.

```json
{
  "project": "/srv/repo",
  "default": "local",
  "risk_bound": 50,
  "min_samples": 3,
  "noise": 0.05,
  "compare": true,
  "comparison_budget_usd": 0,
  "ways": [
    {"id":"local","harness":"/opt/team/local","risk":10,"network":false,"max_cost_usd":0},
    {"id":"candidate","harness":"/opt/team/candidate","risk":15,"network":false,"max_cost_usd":0}
  ]
}
```

Команда `bash dev.sh aipdlc choose --task T-DEMO` объясняет выбор.
Владелец может указать разрешённый способ через `cycle --way candidate --task T-DEMO`.
Для сравнения нужны совпадающие метки и среда. Без меток сопоставляются
попытки одной задачи. Изменение настроек способа исключает старые наблюдения.
При недостатке данных или разнице в пределах шума сохраняется исходный
маршрут. Дополнительная проверка получает тот же снимок, не доставляет файлы
и не подтверждает приёмку.

Для сети дополнительно укажите `network: true`, `route`, соответствующую
`model`, положительный `max_cost_usd`, внешнюю программу `broker` и флаги
`cycle --network --timeout 600`. Предельный срок сессии составляет пятнадцать
минут. Брокер читает строку JSON с полями `version`, `run_id`, `nonce`,
`route`, `model`, `max_cost_usd`, `expires_at`, `socket`. Он открывает
Unix-сокет и возвращает те же поля с `scoped: true`. Брокер хранит временный
ключ, ограничивает срок и расходы. Исполнитель получает
`AIPDLC_PROVIDER_SOCKET` без прямого доступа в сеть. До запуска сравнения
верхняя граница затрат резервируется в файле с суффиксом
`.reservations.jsonl` рядом с политикой. Резерв сохраняется при сбоях.
Бюджет сравнений учитывается отдельно от предела расходов основной попытки.

Повторный сбор результатов требует Docker и kind.

```bash
python3 tests/ci/verify_aipdlc.py
```

Команда `bash scripts/check-aipdlc-evidence.sh`
локально сверяет команды, результаты и дайджесты исходников. Надёжность
отчёта зависит от машины, которая его сформировала. Внешней подписи нет.
Облачный и корпоративный профили исполняются локально. Проверка живого
кластера проводится в kind.

## Порядок работы

1. До запуска согласуйте требование, ожидаемый результат и пример отказа. Работайте в чистой копии. Команда `plan --explain` показывает приоритет и зависимости.
2. Команда `cycle --task ID --dry-run` показывает решение до запуска. Проверяйте состояние через `running`, для остановки используйте `cancel --task ID`. Сохраните вердикт и доказательства.
3. До приёмки изучите изменения и результаты проверок. Ищите пропущенные проверки и выход за рамки задания. Технический результат и решение человека отвечают на разные вопросы.
4. Для выпуска пройдите [испытание развёртывания](aipdlc-release.ru.md). Сверьте запущенную версию, проверьте восстановление и подтверждайте только воспроизводимый инцидент.
5. Зафиксируйте причину и предложите урок. Прежде чем он попадёт в следующий цикл, его должен одобрить человек. Отклоняя неверное предложение, укажите причину.

Эти команды показывают допустимые аргументы. Выполняйте их из корня проекта в новом сеансе.

```bash
bash dev.sh aipdlc task --help
bash dev.sh aipdlc incident --help
bash dev.sh aipdlc lesson --help
bash dev.sh aipdlc sync --help
```

## Следующие шаги

[Корпоративный пилот](corporate-pilot.ru.md) · [Возможности и результаты](ai-evaluation.ru.md) · [Контекст и восстановление](aipdlc-context.ru.md) · [Командный реестр](aipdlc-team.ru.md) · [MCP и источники](integrations.ru.md)

Расширенные примеры сохранились в [исторической версии](https://github.com/AlexanderNarbaev/opencode_initializer/blob/524909ca809809b3bbdd4bd6d944d98e5f6271b2/docs/guides/aipdlc-usage.ru.md). Актуальные параметры смотрите в справке CLI.
