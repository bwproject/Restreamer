#include "control-dock.hpp"

#include <QComboBox>
#include <QFormLayout>
#include <QHBoxLayout>
#include <QJsonArray>
#include <QJsonDocument>
#include <QJsonObject>
#include <QLabel>
#include <QLineEdit>
#include <QListWidget>
#include <QListWidgetItem>
#include <QNetworkAccessManager>
#include <QNetworkReply>
#include <QNetworkRequest>
#include <QPushButton>
#include <QTimer>
#include <QUrl>
#include <QVBoxLayout>

namespace {
constexpr int ID_ROLE = Qt::UserRole;
constexpr int STATE_ROLE = Qt::UserRole + 1;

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
} // namespace

RestreamerControlDock::RestreamerControlDock(QWidget *parent)
    : QWidget(parent), network_(new QNetworkAccessManager(this))
{
    setMinimumSize(360, 420);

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

    root->addWidget(new QLabel("Входящий поток OBS", this));
    sourceCombo_ = new QComboBox(this);
    sourceCombo_->setMinimumContentsLength(18);
    root->addWidget(sourceCombo_);

    root->addWidget(new QLabel("Выходные направления", this));
    destinationList_ = new QListWidget(this);
    destinationList_->setSelectionMode(QAbstractItemView::SingleSelection);
    root->addWidget(destinationList_, 1);

    auto *actions = new QHBoxLayout();
    startButton_ = new QPushButton("Запустить", this);
    stopButton_ = new QPushButton("Остановить", this);
    actions->addWidget(startButton_);
    actions->addWidget(stopButton_);
    root->addLayout(actions);

    statusLabel_ = new QLabel("Укажите URL Restreamer и API-токен.", this);
    statusLabel_->setWordWrap(true);
    root->addWidget(statusLabel_);

    connect(connectButton_, &QPushButton::clicked, this, [this] { refresh(); });
    connect(startButton_, &QPushButton::clicked, this, [this] { startSelected(); });
    connect(stopButton_, &QPushButton::clicked, this, [this] { stopSelected(); });
    connect(destinationList_, &QListWidget::itemSelectionChanged, this, [this] {
        const auto *item = destinationList_->currentItem();
        const QString state = item ? item->data(STATE_ROLE).toString() : QString();
        startButton_->setEnabled(item && state != "connecting" && state != "live" && state != "reconnecting");
        stopButton_->setEnabled(item && (state == "connecting" || state == "live" || state == "reconnecting"));
    });

    startButton_->setEnabled(false);
    stopButton_->setEnabled(false);

    auto *poll = new QTimer(this);
    poll->setInterval(3000);
    connect(poll, &QTimer::timeout, this, [this] {
        if (isConfigured())
            loadStatuses();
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
    request.setRawHeader("Authorization", QByteArray("Bearer ") + tokenEdit_->text().trimmed().toUtf8());
    request.setHeader(QNetworkRequest::ContentTypeHeader, "application/json");

    QNetworkReply *reply = method == "POST" ? network_->post(request, body) : network_->get(request);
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
                QString label = QString("%1  ·  %2  ·  %3  ·  %4")
                    .arg(item->text().section("  ·  ", 0, 1))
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
        startButton_->setEnabled(item && state != "connecting" && state != "live" && state != "reconnecting");
        stopButton_->setEnabled(item && (state == "connecting" || state == "live" || state == "reconnecting"));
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
