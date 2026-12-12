#pragma once

#include <QByteArray>
#include <QString>
#include <QWidget>

#include <functional>

class QComboBox;
class QLineEdit;
class QListWidget;
class QLabel;
class QPushButton;
class QNetworkAccessManager;

class RestreamerControlDock final : public QWidget {
public:
    explicit RestreamerControlDock(QWidget *parent = nullptr);

private:
    QLineEdit *serverEdit_ = nullptr;
    QLineEdit *tokenEdit_ = nullptr;
    QComboBox *sourceCombo_ = nullptr;
    QListWidget *destinationList_ = nullptr;
    QLabel *statusLabel_ = nullptr;
    QLabel *serverStatsLabel_ = nullptr;
    QPushButton *connectButton_ = nullptr;
    QPushButton *addButton_ = nullptr;
    QPushButton *editButton_ = nullptr;
    QPushButton *deleteButton_ = nullptr;
    QPushButton *startButton_ = nullptr;
    QPushButton *stopButton_ = nullptr;
    QNetworkAccessManager *network_ = nullptr;

    QString apiUrl(const QString &path) const;
    bool isConfigured();
    void refresh();
    void loadDestinations();
    void loadSources();
    void loadStatuses();
    void loadServerStats();
    void addDestination();
    void editDestination();
    void deleteDestination();
    void startSelected();
    void stopSelected();
    void sendRequest(const QString &method, const QString &path, const QByteArray &body,
                     const std::function<void(int, const QByteArray &)> &done);
    void setStatus(const QString &message, bool error = false);
};
