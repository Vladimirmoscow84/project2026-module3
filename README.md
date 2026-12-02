# EDU cumulative seed — 03

Это самостоятельный проект для занятия 03. Состояние: **до lesson 03**.
Учебный срез: **React/VKUI bootstrap без экранов, store и mock**. Сервисы этого состояния: **только frontend bootstrap**.

## Перед запуском

Нужен Docker Desktop с работающим daemon. Все данные ниже синтетические;
файл `.env` создаётся локально и не должен попадать в Git или архив.
Проверяйте команды по очереди: при ненулевом коде остановитесь и
исправьте указанную причину до следующей команды.

```bash
docker info || exit $?
cp .env.example .env || exit $?
docker compose --env-file .env config --quiet || exit $?
docker compose --env-file .env build || exit $?
docker compose --env-file .env up -d --wait --wait-timeout 120 frontend || { status=$?; docker compose --env-file .env down --remove-orphans; exit "$status"; }
docker compose --env-file .env ps frontend
```
Если `config` не проходит, проверьте `.env` и обязательные значения. Если
`build` не проходит, оставьте полный вывод Docker для диагностики. После
`up` команда `ps` должна показать ожидаемые сервисы в рабочем состоянии.

Откройте UI: **http://localhost:5173/**. Проверка `curl` ниже отличает
недоступный порт от ошибки в приложении.

## Проверка состояния

```bash
check_status=0
curl -fsS http://localhost:5173/ >/dev/null || check_status=$?
docker compose --env-file .env run --rm --no-deps --entrypoint npm frontend run typecheck || check_status=$?
docker compose --env-file .env ps frontend
docker compose --env-file .env down --remove-orphans
if [ "$check_status" -ne 0 ]; then printf 'Проверка завершилась с кодом %s\n' "$check_status"; exit "$check_status"; fi
```
Команды TypeScript и тестов выполняются внутри собранного frontend image;
host Node/npm не требуются. Backend, PostgreSQL и DS в этом уроке не запускаются.

Личные резюме, пароли, токены, `.env`, node_modules и отчёты не являются
материалами проекта. Весь API этого урока — синтетическая Promise-подмена;
запросов к backend и DS быть не должно.
