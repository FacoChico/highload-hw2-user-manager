# hw2-user-manager — микросервис управления пользователями 

REST API на Go 1.26 поддерживает создание, чтение, обновление и удаление пользователей. Данные хранятся в памяти. События изменения записываются
асинхронно в S3.

## Запуск

```sh
docker compose up -d --build
docker compose ps
curl --retry 10 --retry-all-errors --retry-delay 1 -fsS http://localhost:8080/healthz
```

При готовности `/healthz` возвращает `204`. По умолчанию используется Silo, лимит составляет 1000 запросов/с, размер burst — 100.

### Локальный MinIO

При наличии образа `quay.io/minio/minio:latest` вместо стандартного запуска используется отдельный Compose-проект с собственным томом. Порты `8080` и
`9001` должны быть свободны.

```sh
export COMPOSE_PROJECT_NAME=hw2-user-manager-minio
export S3_IMAGE=quay.io/minio/minio:latest
docker compose up -d --build --pull never
```

## Операции API

```sh
users=http://localhost:8080/api/users
curl -i "$users"
curl -i -X POST "$users" -H 'Content-Type: application/json' \
  -d '{"name":"Anna Ivanova","email":"anna@example.com"}'

# ID берётся из ответа POST
id=1
curl -i "$users/$id"
curl -i -X PUT "$users/$id" -H 'Content-Type: application/json' \
  -d '{"name":"Anna Petrova","email":"anna.p@example.com"}'
curl -i -X DELETE "$users/$id"
```

Ожидаемые статусы в порядке вызовов — `200`, `201`, `200`, `200`, `204`. Некорректные данные дают `400`, неизвестный ID — `404`.

## Аудит и метрики

После успешного `POST`, `PUT` или `DELETE` фоновый обработчик сохраняет JSON-объект в `user-audit/events/`. Объект содержит `event_id`, `action`,
`user_id` и `occurred_at`. Объекты доступны в веб-консоли по адресу `http://localhost:9001` с локальными учётными данными `auditlocal` /
`auditlocal-password`. При сбое записи или переполнении очереди событие фиксируется в журнале приложения, счётчик `user_audit_failures_total`
увеличивается.

`/metrics` публикует `http_requests_total` с метками `method`, `endpoint`, `status` и гистограмму `http_request_duration_seconds`.

## Нагрузочное тестирование

Оба прогона выполняются после запуска Compose. Для macOS `wrk` устанавливается через `brew install wrk`.

```sh
RATE_LIMIT=1000000 RATE_BURST=100 docker compose up -d --no-deps --force-recreate app
curl --retry 10 --retry-all-errors --retry-delay 1 -fsS http://localhost:8080/healthz
wrk -t2 -c20 -d30s http://localhost:8080/api/users

RATE_LIMIT=1000 RATE_BURST=100 docker compose up -d --no-deps --force-recreate app
curl --retry 10 --retry-all-errors --retry-delay 1 -fsS http://localhost:8080/healthz
wrk -t2 -c20 -d10s http://localhost:8080/api/users
curl -fsS http://localhost:8080/metrics | grep '^http_requests_total.*status="429"'
```

| Прогон             | Критерий                                                                                       |
|--------------------|------------------------------------------------------------------------------------------------|
| Производительность | `Requests/sec > 1000`, `Latency Avg < 10 мс`, без `Socket errors` и `Non-2xx or 3xx responses` |
| Лимитер            | Есть строка `Non-2xx or 3xx responses` и ненулевой счётчик со `status="429"`                   |

## Проверка и остановка

```sh
go test -race ./...
docker compose down
```
