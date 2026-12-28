# Пробный выпуск в изолированном контейнере

Используйте тестовую копию проекта, локальный сокет Docker `/var/run/docker.sock` и доверенный образ `alpine:3` из локального кэша. Контейнер отдаёт статический файл по HTTP только через внутренний адрес обратной связи. У него нет доступа к внешней сети, опубликованных портов и подключённых каталогов проекта. Образ не скачивается. Для каждого выпуска нужны уникальное имя и завершённая задача с успешной проверкой, явным одобрением задачи и объявленным обычным файлом до 4 МиБ. Сохраните оба файла и исходные проверки до развёртывания. Правила проекта в `src/data/rights.json` могут запретить развёртывание.

В примере задачи уже создали указанные файлы. Подставьте идентификаторы своих задач. Укажите своё имя в `REVIEWER`, когда будете готовы одобрить выпуск. Сначала одобрите резервную версию, затем новую. Маркер `empty` у резервной версии исключает её самостоятельное развёртывание.

```bash
aipdlc release prepare --title baseline --version 1 --tasks T-baseline --artifacts A-baseline.html --rollback-method docker-pilot --rollback-ref empty
aipdlc release approve --id REL-baseline --by "$REVIEWER"
aipdlc release prepare --title next --version 2 --tasks T-next --artifacts A-next.html --rollback-method docker-pilot --rollback-ref REL-baseline
aipdlc release approve --id REL-next --by "$REVIEWER"
aipdlc release deploy --id REL-next --target docker-pilot --json
aipdlc release running --id REL-next --target docker-pilot --json
```

Сохраните полный идентификатор контейнера из `deployment.id`. Перед переключением на новую версию система проверяет резервную. Проверка работающей версии сверяет SHA-256 ответа HTTP и файла в контейнере с одобренной сборкой. В `knowledge/deployments.jsonl` локальные запуски и запуски с `CI=true` учитываются отдельно. Подмена сборки или потеря доступа к контейнеру прерывает наблюдение.

Повторяйте проверку с интервалом меньше `max_gap` из правила `pilot_http` в `src/data/alarms.json`. Если HTTP остаётся недоступным на протяжении `duration`, система предложит зарегистрировать инцидент в `knowledge/observations.jsonl`. Изучите предложение, укажите его идентификатор в `PROPOSAL` и ответственного в `OWNER`. При подтверждении система повторит проверку и одновременно создаст инцидент и зависимую задачу. После восстановления сервиса или пропуска интервала прежнее предложение теряет силу.

```bash
aipdlc watch monitor --release REL-next --signal pilot_http --samples 3 --interval 1s --json
aipdlc watch confirm --proposal "$PROPOSAL" --by "$REVIEWER" --owner "$OWNER"
aipdlc plan
aipdlc release rollback --id REL-next --target docker-pilot --by "$REVIEWER"
aipdlc release running --id REL-baseline --target docker-pilot
```

Закончив проверку, сверьте сохранённый идентификатор и удалите только этот контейнер командой `docker --host unix:///var/run/docker.sock rm -f "$CONTAINER_ID"`. Его временные файлы исчезнут. Изменение состояния Docker и запись в реестр выполняются отдельно. После прерывания проверьте контейнер и повторно сверьте работающую версию с реестром.

Для автоматической проверки запустите `bash tests/ci/release.sh /absolute/path/to/aipdlc` из корня репозитория. Нужны jq и Python с jsonschema. Временный проект использует тестовые имена проверяющих. Решение о приёмке пилота принимает владелец отдельно.
