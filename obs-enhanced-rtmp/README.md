# ProjectBW Enhanced RTMP для OBS Studio

**Плагин службы OBS Studio, разработанный специально для ProjectBW Restreamer.** Это не универсальная замена Twitch и не способ добавить поддержку многопоточного видео любым сторонним RTMP-серверам.

Плагин добавляет отдельную службу **ProjectBW Restreamer (Enhanced RTMP)**. Благодаря этому OBS может использовать встроенный механизм Enhanced Broadcasting и отправлять поток на вход Restreamer без необходимости подключать аккаунт или выбирать службу Twitch.

> **Статус разработки: панель OBS управляет направлениями; сквозное тестирование OBS → Restreamer → Twitch/YouTube ещё требуется.**

## Для чего нужен плагин

- Передача потока из OBS Studio в ProjectBW Restreamer по Enhanced RTMP / multitrack FLV.
- Создание нескольких видеопотоков с разными параметрами непосредственно в OBS (например, 1080p60, 720p60 и 480p30).
- Создание, редактирование и удаление выходных RTMP/RTMPS направлений в панели OBS.
- Запуск и остановка ретрансляции без перекодирования на стороне Restreamer.
- Просмотр состояния выходов, отправленных байтов, исходящего битрейта и ошибок.
- Мониторинг сервера в OBS: загрузка CPU, использование RAM, uptime, число входящих RTMP-публикаций и суммарные входящий/исходящий битрейты.

## Панель управления в OBS

После загрузки плагина откройте **Вид → Док-панели → ProjectBW Restreamer**.

1. Введите базовый URL Core, например `https://restreamer.example` (без `/api/v3`).
2. Введите API Bearer token.
3. Нажмите **Подключить / обновить**.
4. Создавайте направления Twitch, YouTube, RTMP или RTMPS, задавая URL, stream key и режим дорожек.
5. Выберите активный входящий RTMP-поток OBS и выходное направление.
6. Нажмите **Запустить** или **Остановить**.

При редактировании пустое поле stream key сохраняет существующий ключ. Его можно заменить новым значением или явно удалить через флажок. При удалении направления активная ретрансляция автоматически останавливается сервером.

Панель использует `GET /api/v3/destinations`, `POST /api/v3/destinations`, `PUT /api/v3/destinations/{id}`, `DELETE /api/v3/destinations/{id}`, `GET /api/v3/rtmp` и relay lifecycle endpoints.

API token хранится только в памяти панели и не записывается в конфигурацию OBS. HTTP разрешён только для `localhost` / loopback; для любого удалённого сервера обязательно используйте HTTPS. Панель не следует HTTP-перенаправлениям с заголовком авторизации, проверяет TLS штатными средствами Qt и не отключает проверку сертификата.

## Настройка службы Enhanced RTMP

Откройте **Настройки → Трансляция → Служба → ProjectBW Restreamer (Enhanced RTMP)** и укажите:

- **RTMP ingest URL** — оставьте `auto`, чтобы использовать адрес, возвращённый API Core. Укажите `auto-rtmps`, чтобы предпочесть RTMPS, если TLS ingest включён. Можно задать собственный адрес `rtmp://...` или `rtmps://...`; в таком случае он переопределит адрес из API.
- **Ключ потока** — уникальный ключ для этого входящего канала Restreamer.
- **URL API конфигурации Enhanced Broadcasting** — `https://<домен-Restreamer>/api/v1/rtmp/enhanced/config`. Используйте HTTPS, если OBS подключается к удалённому серверу.

После выбора службы откройте **Настройки → Трансляция** в OBS и включите **Enable Multitrack Video**. Оставьте максимальное количество видеодорожек в режиме Auto или задайте нужный предел. Плагин использует автоматический URL конфигурации Core; вручную включать Config Override не нужно.

## Требования

- OBS Studio 30 или новее со встроенной поддержкой Enhanced Broadcasting / Multitrack Video.
- ProjectBW Restreamer с API конфигурации Enhanced Broadcasting и поддержкой приёма multitrack E-RTMP v2.
- Доступный API Core с правами на чтение направлений и управление relay lifecycle.
- Достаточная производительность кодировщика и пропускная способность для выбранного количества видеопотоков.

## Статус реализации

- [x] Регистрация службы OBS для Enhanced RTMP.
- [x] Панель OBS: подключение к Core API, список входящих потоков и выходных направлений.
- [x] Создание, редактирование и удаление направлений из OBS.
- [x] Запуск и остановка relay из OBS.
- [x] Автоматическое обновление статуса, исходящего битрейта, объёма отправленных данных и ошибок.
- [x] Мониторинг CPU, RAM, uptime и суммарного RTMP ingress/egress в панели OBS.
- [x] API Core для хранения направлений и управления packet-level relay без FFmpeg/transcoding.
- [ ] Сквозная проверка OBS Enhanced Broadcasting → Restreamer → Twitch/YouTube на реальных аккаунтах.
- [ ] Проверка Windows/macOS сборок панели и release-пакетов.

## Настройка API Restreamer

Если в Core задан `rtmp.token`, добавьте тот же токен в URL API конфигурации:

`https://<домен-Restreamer>/api/v1/rtmp/enhanced/config?token=<RTMP_TOKEN>`

Core проверит этот токен при запросе конфигурации и добавит его в URL входящего RTMP-потока. Используйте HTTPS и не публикуйте URL с токеном. Если `rtmp.token` не задан, параметр не требуется.

Первый совместимый профиль использует H.264 через встроенный OBS encoder `obs_x264` и AAC для live-аудио; при включённом VOD track OBS также получает отдельную AAC-конфигурацию. Core возвращает до трёх дорожек по умолчанию и до пяти, если OBS явно запрашивает больше.

## Сборка (Linux)

Установите файлы разработки OBS и Qt6:

```bash
sudo apt-get install cmake ninja-build libobs-dev qt6-base-dev
cmake -S . -B build -G Ninja -DCMAKE_BUILD_TYPE=RelWithDebInfo -DENABLE_FRONTEND_API=ON -DENABLE_QT=ON
cmake --build build --parallel
```

Для Windows используйте workflow `.github/workflows/build-obs-plugin.yml` и установите папку `bw-enhanced-rtmp` из ZIP в `%ProgramData%\\obs-studio\\plugins`.

## Безопасность

- Ключ потока OBS помечен как поле пароля; не записывайте его в логи.
- API Bearer token панели не сохраняется на диск.
- Используйте HTTPS для удалённого Restreamer.
- Не отключайте проверку TLS-сертификатов.

## Связанные проекты

- [ProjectBW Restreamer](https://github.com/bwproject/Restreamer)
- [OBS Studio](https://github.com/obsproject/obs-studio)
