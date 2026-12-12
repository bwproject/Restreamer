#include "control-dock.hpp"

#include <QCheckBox>
#include <QComboBox>
#include <QDialog>
#include <QDialogButtonBox>
#include <QFormLayout>
#include <QHash>
#include <QHBoxLayout>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QListWidgetItem>
#include <QMessageBox>
#include <QNetworkAccessManager>
#include <QNetworkReply>
#include <QNetworkRequest>
#include <QPushButton>
#include <QSpinBox>
#include <QStandardItemModel>
#include <QTimer>
#include <QUrl>
#include <QVBoxLayout>

namespace {
constexpr int ID_ROLE = Qt::UserRole;
constexpr int STATE_ROLE = Qt::UserRole + 1;
constexpr int DESTINATION_ROLE = Qt::UserRole + 2;

QString formatBytes(quint64 bytes)
{
    const char *units[] = {"B", "KB", "MB", "GB"};
    double value = static_cast<double>(bytes);
    int unit = 0;
    while (value >= 1024.0 && unit < 3) {
        value /= 1024.0;
        ++unit;
    }
    return QString("%1 %2").arg(value, 0, 'f', unit == 0 ? 0 : 1).arg(units[unit]);
}

QString formatBitrate(quint64 bitsPerSecond)
{
    if (bitsPerSecond >= 1000000)
        return QString("%1 Mbps").arg(bitsPerSecond / 1000000.0, 0, 'f', 2);
    if (bitsPerSecond >= 1000)
        return QString("%1 Kbps").arg(bitsPerSecond / 1000.0, 0, 'f', 1);
    return QString("%1 bps").arg(bitsPerSecond);
}

class DestinationDialog final : public QDialog {
public:
    DestinationDialog(bool editing, const QJsonObject &existing, QWidget *parent = nullptr)
        : QDialog(parent), editing_(editing)
    {
        setWindowTitle(editing ? "Изменить направление" : "Новое направление");
        setMinimumWidth(420);

        auto *root = new QVBoxLayout(this);
        auto *form = new QFormLayout();

        name_ = new QLineEdit(existing.value("name").toString(), this);
        provider_ = new QComboBox(this);
        provider_->addItem("Twitch", "twitch");
        provider_->addItem("YouTube", "youtube");
        provider_->addItem("RTMP", "rtmp");
        provider_->addItem("RTMPS", "rtmps");
        const int providerIndex = provider_->findData(existing.value("provider").toString("twitch"));
        provider_->setCurrentIndex(providerIndex >= 0 ? providerIndex : 0);

        url_ = new QLineEdit(existing.value("url").toString(), this);
        url_->setPlaceholderText("rtmps://server.example/app");

        streamKey_ = new QLineEdit(this);
        streamKey_->setEchoMode(QLineEdit::Password);
        streamKey_->setPlaceholderText(editing ? "Оставьте пустым, чтобы сохранить текущий ключ" : "Stream key");

        trackMode_ = new QComboBox(this);
        trackMode_->addItem("Одна видеодорожка", "single");
        trackMode_->addItem("Все дорожки (Enhanced RTMP)", "multitrack");
        const int modeIndex = trackMode_->findData(existing.value("track_mode").toString("single"));
        trackMode_->setCurrentIndex(modeIndex >= 0 ? modeIndex : 0);

        trackId_ = new QSpinBox(this);
        trackId_->setRange(0, 31);
        trackId_->setValue(existing.value("track_id").toInt(0));

        clearKey_ = new QCheckBox("Удалить сохранённый stream key", this);
        clearKey_->setVisible(editing);

        errorLabel_ = new QLabel(this);
        errorLabel_->setWordWrap(true);
        errorLabel_->setStyleSheet("color: #e06c75;");

        form->addRow("Название", name_);
        form->addRow("Площадка", provider_);
        form->addRow("RTMP/RTMPS URL", url_);
        form->addRow("Stream key", streamKey_);
        form->addRow("Режим дорожек", trackMode_);
        form->addRow("Номер видеодорожки", trackId_);
        if (editing)
            form->addRow("", clearKey_);
        root->addLayout(form);
        root->addWidget(errorLabel_);

        auto *buttons = new QDialogButtonBox(QDialogButtonBox::Save | QDialogButtonBox::Cancel, this);
        root->addWidget(buttons);
        connect(buttons, &QDialogButtonBox::accepted, this, [this] {
            if (!validate())
                return;
            QDialog::accept();
        });
        connect(buttons, &QDialogButtonBox::rejected, this, &QDialog::reject);

        const auto updateMultiTrackAvailability = [this] {
            const int multiIndex = trackMode_->findData("multitrack");
            auto *model = qobject_cast<QStandardItemModel *>(trackMode_->model());
            if (model && multiIndex >= 0 && model->item(multiIndex))
                model->item(multiIndex)->setEnabled(provider_->currentData().toString() == "twitch");
        };
        connect(provider_, &QComboBox::currentTextChanged, this, [this, updateMultiTrackAvailability](const QString &) {
            if (provider_->currentData().toString() != "twitch" &&
                trackMode_->currentData().toString() == "multitrack")
                trackMode_->setCurrentIndex(trackMode_->findData("single"));
            updateMultiTrackAvailability();
        });
        connect(trackMode_, &QComboBox::currentTextChanged, this, [this](const QString &) {
            trackId_->setEnabled(trackMode_->currentData().toString() == "single");
        });
        if (editing_) {
            connect(clearKey_, &QCheckBox::toggled, streamKey_, [this](bool checked) {
                streamKey_->setEnabled(!checked);
            });
        }
        trackId_->setEnabled(trackMode_->currentData().toString() == "single");
        updateMultiTrackAvailability();
    }

    QJsonObject payload() const
    {
        QJsonObject result;
        result.insert("name", name_->text().trimmed());
        result.insert("provider", provider_->currentData().toString());
        result.insert("url", url_->text().trimmed());
        result.insert("track_mode", trackMode_->currentData().toString());
        result.insert("track_id", trackId_->value());
        if (!streamKey_->text().isEmpty())
            result.insert("stream_key", streamKey_->text());
        if (editing_ && clearKey_->isChecked())
            result.insert("clear_stream_key", true);
        return result;
    }

private:
    bool validate()
    {
        if (name_->text().trimmed().isEmpty()) {
            errorLabel_->setText("Укажите название направления.");
            return false;
        }
        const QUrl target(url_->text().trimmed());
        if (!target.isValid() || target.host().isEmpty() ||
            (target.scheme() != "rtmp" && target.scheme() != "rtmps") ||
            !target.userInfo().isEmpty() || !target.query().isEmpty() || !target.fragment().isEmpty()) {
            errorLabel_->setText("Укажите корректный RTMP/RTMPS URL без логина, пароля и query-параметров.");
            return false;
        }
        if (!editing_ && streamKey_->text().trimmed().isEmpty()) {
            errorLabel_->setText("Для нового направления stream key обязателен.");
            return false;
        }
        if (trackMode_->currentData().toString() == "multitrack" &&
            provider_->currentData().toString() != "twitch") {
            errorLabel_->setText("Enhanced RTMP multitrack сейчас поддерживается только для Twitch.");
            return false;
        }
        errorLabel_->clear();
        return true;
    }

    bool editing_ = false;
    QLineEdit *name_ = nullptr;
    QComboBox *provider_ = nullptr;
    QLineEdit *url_ = nullptr;
    QLineEdit *streamKey_ = nullptr;
    QComboBox *trackMode_ = nullptr;
    QSpinBox *trackId_ = nullptr;
    QCheckBox *clearKey_ = nullptr;
    QLabel *errorLabel_ = nullptr;
};
} // namespace

RestreamerControlDock::RestreamerControlDock(QWidget *parent)
    : QWidget(parent), network_(new QNetworkAccessManager(this))
{
    setMinimumSize(400, 500);

    auto *root = new QVBoxLayout(this);
    auto *connection = new QFormLayout();

    serverEdit_ = new QLineEdit("http://127.0.0.1:8080", this);
    serverEdit_->setPlaceholderText("https://restreamer.example");
    tokenEdit_ = new QLineEdit(this);
    tokenEdit_->setEchoMode(QLineEdit::Password);
    tokenEdit_->setPlaceholderText("API Bearer token");

    connection->addRow("Restreamer URL", serverEdit_);
    connection->addRow("API token", tokenEdit_);
    root->addLayout(connection);

    auto *connectionButtons = new QHBoxLayout();
    connectButton_ = new QPushButton("Подключить / обновить", this);
    connectionButtons->addWidget(connectButton_);
    root->addLayout(connectionButtons);

    serverStatsLabel_ = new QLabel("Сервер: ожидание данных…", this);
    serverStatsLabel_->setWordWrap(true);
    serverStatsLabel_->setTextInteractionFlags(Qt::TextSelectableByMouse);
    root->addWidget(serverStatsLabel_);

    root->addWidget(new QLabel("Входящий поток OBS", this));
    sourceCombo_ = new QComboBox(this);
    sourceCombo_->setMinimumContentsLength(18);
    root->addWidget(sourceCombo_);

    root->addWidget(new QLabel("Выходные направления", this));
    destinationList_ = new QListWidget(this);
    destinationList_->setSelectionMode(QAbstractItemView::SingleSelection);
    root->addWidget(destinationList_, 1);

    auto *manageActions = new QHBoxLayout();
    addButton_ = new QPushButton("Добавить", this);
    editButton_ = new QPushButton("Изменить", this);
    deleteButton_ = new QPushButton("Удалить", this);
    manageActions->addWidget(addButton_);
    manageActions->addWidget(editButton_);
    manageActions->addWidget(deleteButton_);
    root->addLayout(manageActions);

    auto *relayActions = new QHBoxLayout();
    startButton_ = new QPushButton("Запустить", this);
    stopButton_ = new QPushButton("Остановить", this);
    relayActions->addWidget(startButton_);
    relayActions->addWidget(stopButton_);
    root->addLayout(relayActions);

    statusLabel_ = new QLabel("Укажите URL Restreamer и API-токен.", this);
    statusLabel_->setWordWrap(true);
    root->addWidget(statusLabel_);

    connect(connectButton_, &QPushButton::clicked, this, [this] { refresh(); });
    connect(addButton_, &QPushButton::clicked, this, [this] { addDestination(); });
    connect(editButton_, &QPushButton::clicked, this, [this] { editDestination(); });
    connect(deleteButton_, &QPushButton::clicked, this, [this] { deleteDestination(); });
    connect(startButton_, &QPushButton::clicked, this, [this] { startSelected(); });
    connect(stopButton_, &QPushButton::clicked, this, [this] { stopSelected(); });
    connect(sourceCombo_, &QComboBox::currentTextChanged, this, [this](const QString &) {
        const auto *item = destinationList_->currentItem();
        const QString state = item ? item->data(STATE_ROLE).toString() : QString();
        const bool active = state == "connecting" || state == "live" || state == "reconnecting";
        startButton_->setEnabled(item && !active && !sourceCombo_->currentData().toString().isEmpty());
    });
    connect(destinationList_, &QListWidget::itemSelectionChanged, this, [this] {
        const auto *item = destinationList_->currentItem();
        const QString state = item ? item->data(STATE_ROLE).toString() : QString();
        const bool selected = item != nullptr;
        const bool active = state == "connecting" || state == "live" || state == "reconnecting";
        startButton_->setEnabled(selected && !active && !sourceCombo_->currentData().toString().isEmpty());
        stopButton_->setEnabled(selected && active);
        editButton_->setEnabled(selected && !active);
        deleteButton_->setEnabled(selected);
    });

    startButton_->setEnabled(false);
    stopButton_->setEnabled(false);
    editButton_->setEnabled(false);
    deleteButton_->setEnabled(false);

    auto *poll = new QTimer(this);
    poll->setInterval(3000);
    connect(poll, &QTimer::timeout, this, [this] {
        if (isConfigured()) {
            loadSources();
            loadStatuses();
            loadServerStats();
        }
    });
    poll->start();
}

QString RestreamerControlDock::apiUrl(const QString &path) const
{
    QString base = serverEdit_->text().trimmed();
    while (base.endsWith('/'))
        base.chop(1);
    return base + path;
}

bool RestreamerControlDock::isConfigured()
{
    const QUrl base(serverEdit_->text().trimmed());
    if (!base.isValid() || base.host().isEmpty() ||
        (base.scheme() != "http" && base.scheme() != "https") ||
        !base.userInfo().isEmpty() || !base.query().isEmpty() || !base.fragment().isEmpty()) {
        setStatus("Укажите корректный URL Restreamer (http:// или https://), без логина и пароля.", true);
        return false;
    }

    const QString host = base.host().toLower();
    const bool loopback = host == "localhost" || host == "127.0.0.1" || host == "::1";
    if (base.scheme() == "http" && !loopback) {
        setStatus("Для удалённого Restreamer используйте HTTPS: HTTP передаёт API-токен без шифрования.", true);
        return false;
    }

    if (tokenEdit_->text().trimmed().isEmpty()) {
        setStatus("Введите API Bearer token.", true);
        return false;
    }
    return true;
}

void RestreamerControlDock::setStatus(const QString &message, bool error)
{
    statusLabel_->setText(message);
    statusLabel_->setStyleSheet(error ? "color: #e06c75;" : "");
}

void RestreamerControlDock::sendRequest(const QString &method, const QString &path, const QByteArray &body,
                                        const std::function<void(int, const QByteArray &)> &done)
{
    QNetworkRequest request(QUrl(apiUrl(path)));
    // Never forward the API bearer token through an HTTP redirect to another host.
    request.setAttribute(QNetworkRequest::RedirectPolicyAttribute, QNetworkRequest::ManualRedirectPolicy);
    request.setRawHeader("Authorization", QByteArray("Bearer ") + tokenEdit_->text().trimmed().toUtf8());
    request.setHeader(QNetworkRequest::ContentTypeHeader, "application/json");

    QNetworkReply *reply = nullptr;
    if (method == "POST")
        reply = network_->post(request, body);
    else if (method == "PUT")
        reply = network_->put(request, body);
    else if (method == "DELETE")
        reply = network_->deleteResource(request);
    else
        reply = network_->get(request);

    auto *timeout = new QTimer(reply);
    timeout->setSingleShot(true);
    connect(timeout, &QTimer::timeout, reply, &QNetworkReply::abort);
    timeout->start(10000);

    connect(reply, &QNetworkReply::finished, this, [reply, timeout, done] {
        timeout->stop();
        const int status = reply->attribute(QNetworkRequest::HttpStatusCodeAttribute).toInt();
        const QByteArray payload = reply->readAll();
        const QString networkError = reply->errorString();
        reply->deleteLater();
        if (status == 0)
            done(0, networkError.toUtf8());
        else
            done(status, payload);
    });
}

void RestreamerControlDock::refresh()
{
    if (!isConfigured())
        return;
    setStatus("Подключение к Restreamer…");
    loadDestinations();
    loadSources();
    loadStatuses();
    loadServerStats();
}

void RestreamerControlDock::loadDestinations()
{
    sendRequest("GET", "/api/v3/destinations", {}, [this](int status, const QByteArray &payload) {
        if (status < 200 || status >= 300) {
            setStatus(status == 0 ? QString::fromUtf8(payload) :
                      QString("Не удалось получить направления (HTTP %1).").arg(status), true);
            return;
        }

        const QJsonDocument document = QJsonDocument::fromJson(payload);
        if (!document.isArray()) {
            setStatus("Restreamer вернул некорректный список направлений.", true);
            return;
        }

        destinationList_->clear();
        for (const QJsonValue &value : document.array()) {
            const QJsonObject destination = value.toObject();
            auto *item = new QListWidgetItem(
                QString("%1  ·  %2").arg(destination.value("name").toString())
                                   .arg(destination.value("provider").toString().toUpper()),
                destinationList_);
            item->setData(ID_ROLE, destination.value("id").toString());
            item->setData(STATE_ROLE, "stopped");
            item->setData(DESTINATION_ROLE, destination);
        }
        setStatus(QString("Направлений: %1. Статус обновляется автоматически.").arg(destinationList_->count()));
        loadStatuses();
    });
}

void RestreamerControlDock::loadSources()
{
    sendRequest("GET", "/api/v3/rtmp", {}, [this](int status, const QByteArray &payload) {
        if (status < 200 || status >= 300)
            return;
        const QJsonDocument document = QJsonDocument::fromJson(payload);
        if (!document.isArray())
            return;

        const QString selected = sourceCombo_->currentData().toString();
        sourceCombo_->clear();
        for (const QJsonValue &value : document.array()) {
            const QString name = value.toObject().value("name").toString();
            if (!name.isEmpty())
                sourceCombo_->addItem(name, name);
        }
        const int index = sourceCombo_->findData(selected);
        if (index >= 0)
            sourceCombo_->setCurrentIndex(index);
        if (sourceCombo_->count() == 0)
            sourceCombo_->addItem("Нет активных входящих потоков", QString());
    });
}

void RestreamerControlDock::loadStatuses()
{
    sendRequest("GET", "/api/v3/destinations/status", {}, [this](int status, const QByteArray &payload) {
        if (status < 200 || status >= 300)
            return;
        const QJsonDocument document = QJsonDocument::fromJson(payload);
        if (!document.isArray())
            return;

        for (const QJsonValue &value : document.array()) {
            const QJsonObject relay = value.toObject();
            const QString id = relay.value("id").toString();
            for (int i = 0; i < destinationList_->count(); ++i) {
                QListWidgetItem *item = destinationList_->item(i);
                if (item->data(ID_ROLE).toString() != id)
                    continue;

                const QString state = relay.value("state").toString("stopped");
                item->setData(STATE_ROLE, state);
                const quint64 bytes = static_cast<quint64>(relay.value("bytes_sent").toDouble());
                const quint64 bitrate = static_cast<quint64>(relay.value("bitrate_bps").toDouble());
                const QString error = relay.value("last_error").toString();
                const QJsonObject destination = item->data(DESTINATION_ROLE).value<QJsonObject>();
                QString label = QString("%1  ·  %2  ·  %3  ·  %4")
                    .arg(destination.value("name").toString() + "  ·  " +
                         destination.value("provider").toString().toUpper())
                    .arg(state.toUpper())
                    .arg(formatBitrate(bitrate))
                    .arg(formatBytes(bytes));
                if (!error.isEmpty())
                    label += QString("\n%1").arg(error);
                item->setText(label);
                break;
            }
        }

        const auto *item = destinationList_->currentItem();
        const QString state = item ? item->data(STATE_ROLE).toString() : QString();
        const bool selected = item != nullptr;
        const bool active = state == "connecting" || state == "live" || state == "reconnecting";
        startButton_->setEnabled(selected && !active && !sourceCombo_->currentData().toString().isEmpty());
        stopButton_->setEnabled(selected && active);
        editButton_->setEnabled(selected && !active);
        deleteButton_->setEnabled(selected);
    });
}

void RestreamerControlDock::loadServerStats()
{
    // Session collector exposes the live RTMP publisher and subscriber bitrates.
    sendRequest("GET", "/api/v3/session/active?collectors=rtmp", {}, [this](int status, const QByteArray &payload) {
        if (status < 200 || status >= 300)
            return;

        const QJsonObject root = QJsonDocument::fromJson(payload).object();
        const QJsonArray sessions = root.value("rtmp").toArray();
        int publishers = 0;
        double incomingKbit = 0.0;
        double outgoingKbit = 0.0;
        for (const QJsonValue &value : sessions) {
            const QJsonObject session = value.toObject();
            const QString extra = session.value("extra").toString();
            if (extra.startsWith("publish:")) {
                ++publishers;
                incomingKbit += session.value("bandwidth_rx_kbit").toDouble();
            } else {
                outgoingKbit += session.value("bandwidth_tx_kbit").toDouble();
            }
        }

        const QString sessionSummary = QString("RTMP: %1 входящих · IN %2 Mbps · OUT %3 Mbps")
            .arg(publishers)
            .arg(incomingKbit / 1024.0, 0, 'f', 2)
            .arg(outgoingKbit / 1024.0, 0, 'f', 2);

        QJsonObject query;
        query.insert("timerange_sec", 0);
        query.insert("interval_sec", 0);
        QJsonArray metrics;
        for (const QString &name : {QString("cpu_user"), QString("cpu_system"),
                                    QString("mem_total"), QString("mem_free"),
                                    QString("uptime_uptime")}) {
            QJsonObject metric;
            metric.insert("name", name);
            metric.insert("labels", QJsonObject());
            metrics.append(metric);
        }
        query.insert("metrics", metrics);

        sendRequest("POST", "/api/v3/metrics",
                    QJsonDocument(query).toJson(QJsonDocument::Compact),
                    [this, sessionSummary](int metricStatus, const QByteArray &metricPayload) {
            if (metricStatus < 200 || metricStatus >= 300) {
                serverStatsLabel_->setText(sessionSummary + "\nСистемные метрики недоступны.");
                return;
            }

            const QJsonObject response = QJsonDocument::fromJson(metricPayload).object();
            const QJsonArray values = response.value("metrics").toArray();
            QHash<QString, double> latest;
            for (const QJsonValue &entry : values) {
                const QJsonObject metric = entry.toObject();
                const QJsonArray samples = metric.value("values").toArray();
                if (samples.isEmpty())
                    continue;
                const QJsonArray sample = samples.last().toArray();
                if (sample.size() >= 2)
                    latest.insert(metric.value("name").toString(), sample.at(1).toDouble());
            }

            const double cpu = latest.value("cpu_user") + latest.value("cpu_system");
            const double total = latest.value("mem_total");
            const double free = latest.value("mem_free");
            const double usedPercent = total > 0.0 ? ((total - free) / total) * 100.0 : 0.0;
            const quint64 uptime = static_cast<quint64>(latest.value("uptime_uptime"));
            const quint64 days = uptime / 86400;
            const quint64 hours = (uptime % 86400) / 3600;
            const quint64 minutes = (uptime % 3600) / 60;

            serverStatsLabel_->setText(
                QString("Сервер: CPU %1% · RAM %2% (%3 / %4) · Uptime %5д %6ч %7м\n%8")
                    .arg(cpu, 0, 'f', 1)
                    .arg(usedPercent, 0, 'f', 1)
                    .arg(formatBytes(static_cast<quint64>(qMax(0.0, total - free))))
                    .arg(formatBytes(static_cast<quint64>(qMax(0.0, total))))
                    .arg(days).arg(hours).arg(minutes)
                    .arg(sessionSummary));
        });
    });
}

void RestreamerControlDock::addDestination()
{
    if (!isConfigured())
        return;
    DestinationDialog dialog(false, QJsonObject(), this);
    if (dialog.exec() != QDialog::Accepted)
        return;
    sendRequest("POST", "/api/v3/destinations",
                QJsonDocument(dialog.payload()).toJson(QJsonDocument::Compact),
                [this](int status, const QByteArray &payload) {
        if (status == 201) {
            setStatus("Направление создано.");
            loadDestinations();
        } else {
            setStatus(QString("Не удалось создать направление (HTTP %1): %2")
                          .arg(status).arg(QString::fromUtf8(payload)), true);
        }
    });
}

void RestreamerControlDock::editDestination()
{
    if (!isConfigured())
        return;
    const auto *item = destinationList_->currentItem();
    if (!item)
        return;
    const QString id = item->data(ID_ROLE).toString();
    const QJsonObject existing = item->data(DESTINATION_ROLE).value<QJsonObject>();
    DestinationDialog dialog(true, existing, this);
    if (dialog.exec() != QDialog::Accepted)
        return;
    sendRequest("PUT", QString("/api/v3/destinations/%1").arg(id),
                QJsonDocument(dialog.payload()).toJson(QJsonDocument::Compact),
                [this](int status, const QByteArray &payload) {
        if (status == 200) {
            setStatus("Настройки направления сохранены.");
            loadDestinations();
        } else {
            setStatus(QString("Не удалось изменить направление (HTTP %1): %2")
                          .arg(status).arg(QString::fromUtf8(payload)), true);
        }
    });
}

void RestreamerControlDock::deleteDestination()
{
    if (!isConfigured())
        return;
    const auto *item = destinationList_->currentItem();
    if (!item)
        return;
    const QString id = item->data(ID_ROLE).toString();
    const QString name = item->data(DESTINATION_ROLE).value<QJsonObject>().value("name").toString();
    if (QMessageBox::question(this, "Удалить направление",
                              QString("Удалить «%1»? Активная ретрансляция будет остановлена.").arg(name),
                              QMessageBox::Yes | QMessageBox::No, QMessageBox::No) != QMessageBox::Yes)
        return;

    sendRequest("DELETE", QString("/api/v3/destinations/%1").arg(id), {},
                [this](int status, const QByteArray &payload) {
        if (status == 204) {
            setStatus("Направление удалено.");
            loadDestinations();
        } else {
            setStatus(QString("Не удалось удалить направление (HTTP %1): %2")
                          .arg(status).arg(QString::fromUtf8(payload)), true);
        }
    });
}

void RestreamerControlDock::startSelected()
{
    if (!isConfigured())
        return;
    const auto *item = destinationList_->currentItem();
    const QString source = sourceCombo_->currentData().toString();
    if (!item || source.isEmpty()) {
        setStatus("Выберите активный входящий поток и направление.", true);
        return;
    }

    QJsonObject body;
    body.insert("source_path", source);
    const QString id = item->data(ID_ROLE).toString();
    sendRequest("POST", QString("/api/v3/destinations/%1/start").arg(id),
                QJsonDocument(body).toJson(QJsonDocument::Compact),
                [this](int status, const QByteArray &payload) {
        if (status == 202) {
            setStatus("Команда запуска принята. Ожидаю подключение к площадке.");
            loadStatuses();
        } else {
            setStatus(QString("Не удалось запустить направление (HTTP %1): %2")
                          .arg(status).arg(QString::fromUtf8(payload)), true);
        }
    });
}

void RestreamerControlDock::stopSelected()
{
    if (!isConfigured())
        return;
    const auto *item = destinationList_->currentItem();
    if (!item)
        return;
    const QString id = item->data(ID_ROLE).toString();
    sendRequest("POST", QString("/api/v3/destinations/%1/stop").arg(id), {},
                [this](int status, const QByteArray &) {
        if (status == 204) {
            setStatus("Направление остановлено.");
            loadStatuses();
        } else {
            setStatus(QString("Не удалось остановить направление (HTTP %1).").arg(status), true);
        }
    });
}
