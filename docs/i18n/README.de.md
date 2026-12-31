<!-- Made by tools/site/i18n.py from tools/site/i18n/de/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Português](README.pt.md) · [Español](README.es.md) · **Deutsch** · [Italiano](README.it.md)

> Dies ist eine Übersetzung. Maßgeblich ist der englische Text. Sie wurde noch nicht von einer Person mit Deutsch als Muttersprache geprüft. [Korrekturen sind willkommen](https://github.com/efops/capsule/blob/main/tools/site/i18n/de/home.json). [Dieselbe Seite auf Englisch](https://runcapsule.io/).

**Ihre Linux-Server führen nur aus, was Sie freigegeben haben, und führen einen signierten Nachweis über jede Ausführung.**

capsule führt nichts aus, was nicht versiegelt, vertrauenswürdig und erlaubt ist. Eine Kapsel ist ein gewöhnliches Verzeichnis: ein Manifest, ein Root-Dateisystem und eine Signatur über beides. Der Host prüft alle drei, bevor etwas startet, und sperrt das Programm dann in eine Kernel-Sandbox.

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

[runcapsule.io/de](https://runcapsule.io/de/)

## Warum capsule

Aus drei Gründen, in dieser Reihenfolge: Es ist durch seine Bauweise sicher, es gibt sehr wenig zu betreiben, und es wächst mit Ihnen in beide Richtungen.

### Sicher durch Bauweise

- **Nichts startet ungeprüft.** Ein gültiges Siegel, ein Unterzeichner, dem dieser Host vertraut, und die darin versiegelten Bedingungen. Einen anderen Weg, ein Programm zu starten, gibt es nicht.
- **Die Regeln reisen mit dem Release.** Zwei namentlich genannte Freigebende, ein Zeitfenster, eine Liste von Hosts: alles mit unterschrieben, sodass es später niemand lockert.
- **Ein Protokoll, das niemand unbemerkt ändert.** Jeder Lauf und jede Ablehnung, auf dem Host signiert und verkettet.
- **Der Kernel hält jede Datei am Siegel fest**, während das Programm läuft, wo das Dateisystem es kann.
- **Post-Quanten-Signaturen und -Schlüsselaustausch.** Jeweils ein klassisches und ein Post-Quanten-Verfahren zusammen, und beide müssen standhalten.

### Einfach zu betreiben

- **Nichts zu betreiben.** Kein Daemon, keine Registry, keine Control Plane, kein Cluster, der aktualisiert werden muss. Wenn nichts läuft, läuft nichts von capsule.
- **Ein Release ist ein Verzeichnis.** Öffnen, vergleichen, kopieren, dort aufbewahren, wo Ihre Dateien schon liegen.
- **Eine Zeile zum Installieren**, aus signierten Paketen für neun Distributionen, und es läuft ohne root.
- **Keine Remote-Shell zu bewachen.** Operatoren unterschreiben Befehle aus einem festen Satz; Hosts holen sie ab, prüfen sie und antworten.
- **Es kostet fast nichts.** Etwa 6 MB je laufender Kapsel und 17 bis 50 ms für einen Start.

### Skaliert in beide Richtungen

- **Nach oben.** Grenzen für Speicher, CPU und Prozesse ändern sich an der laufenden Kapsel, und der Speicher kann von selbst wachsen, bevor er ausgeht.
- **In die Breite.** Replikate kommen unter Last hinzu und verschwinden danach wieder, alle hinter einem Port.
- **Über Hosts hinweg.** Eine Flotte skaliert als Ganzes und übernimmt für einen ausgefallenen Host, ohne Scheduler und ohne Leader.
- **Die Obergrenze ist signiert.** Wie weit eine Kapsel wachsen darf, gehört zu ihrem Siegel.

### Im Großunternehmen

- **Nachweise für ein Audit.** Jeder Start ist an eine Signatur und ein signiertes Protokoll gebunden, und `capsule inspect` sagt, warum ein Host ein Release ausführen würde oder nicht.
- **Funktionstrennung im Release selbst**, nicht in einer Pipeline, die jemand bearbeiten kann: Es startet nicht ohne die Freigaben, die es nennt.
- **Kein neues zentrales System zu verteidigen.** Nichts hält die Schlüssel zu allen Maschinen. Hosts holen signierte Befehle ab, und jeder entscheidet für sich.
- **Hosts arbeiten weiter, wenn nichts Zentrales erreichbar ist**: Filialen, Werke, absichtlich abgetrennte Netze.
- **Bereit für Post-Quanten-Anforderungen**, schon heute und auf der höchsten Standardstufe.

### Im Startup

- **Kein Plattformteam.** Eine Binärdatei, der Speicher, den Sie schon haben, und Befehle, die auf eine Seite passen.
- **Dasselbe von einer Maschine bis zur Flotte.** Die Kapsel, die Sie auf einer Maschine ausgeführt haben, ist die, die eine Flotte platziert und wiederherstellt.
- **Eine kleine Rechnung.** Keine Maschinen für eine Control Plane und eine Sandbox, deren Kosten nicht messbar sind.
- **Sicherheit, die Sie sonst später nachrüsten**, ist vom ersten Lauf an da: signierte Releases, eine Sandbox, ein Protokoll.
- **Frei zu nutzen und zu ändern.** Der Quellcode ist für alle lesbar, und jede Version wird nach zwei Jahren Apache 2.0.

Was es nicht ist: unabhängig geprüft, alt oder das Werk vieler. Es ist jung und von einem einzigen Autor geschrieben, und weiter unten steht, wo etwas anderes besser passt.

## Warum capsule und nicht der übliche Weg

Die meisten Wege, unter Linux Software auszuführen, haben eine von zwei Formen: eine Engine, die Images lädt und ausführt, oder ein Cluster mit einer Control Plane. capsule ist keines von beiden. Dieselben Fragen an alle drei:

|  | Eine Engine, die Images ausführt | Ein Cluster mit einer Control Plane | capsule |
| --- | --- | --- | --- |
| Was läuft, wenn nichts läuft? | Oft ein Daemon, als root. Wo es keinen gibt, gibt es immer noch Images und eine Registry. | Eine Control Plane: ein API-Server, ein Speicher, ein Scheduler und ein Agent auf jeder Maschine. | Nichts. `capsule run` ist der Elternprozess des Programms und endet mit ihm. |
| Was entscheidet, ob ein Programm starten darf? | Wer die Engine erreichen kann. Signaturen sind optional und werden von eigenen Werkzeugen geprüft. | Zugriffsregeln in der Control Plane und Admission-Erweiterungen, die Sie installieren und am Laufen halten. | Der Host selbst: ein gültiges Siegel, ein Unterzeichner, dem er vertraut, und die darin versiegelten Bedingungen. Die Prüfung ist der einzige Weg hinein. |
| Wo stehen die Regeln für ein Release? | Außerhalb: in Pipelines und in Gewohnheiten. | Außerhalb: in Richtlinien, die jemand später ändern kann. | In dem, was signiert ist: Freigaben genannter Personen, Zeitfenster, Hostlisten, Zahl der Läufe. Niemand kann sie später lockern. |
| Was ist ein Release? | Schichten in einem Image-Format, dem Namen nach aus einer Registry geladen. | Dieselben Images, mit Dokumenten, die beschreiben, wie sie auszuführen sind. | Ein Verzeichnis, das Sie öffnen, vergleichen und kopieren können, dort, wo Ihre Dateien schon liegen. |
| Wer verteilt die Arbeit auf die Maschinen? | Niemand; Sie fügen einen Orchestrator hinzu. | Ein Scheduler und ein Leader, die laufen müssen und verteidigt werden müssen. | Jeder Host für sich: Alle errechnen dieselbe Platzierung aus einer signierten Datei und einer öffentlichen Zufallsquelle und übernehmen per Lease. |
| Was müssen Sie betreiben? | Die Engine, eine Registry und, wenn Sie wollen, Signaturwerkzeuge. | Einen Cluster: seine Upgrades, seine Zertifikate und seinen Speicher. | Eine statische Binärdatei und einfache Dateien. |
| Was hält einem Quantencomputer stand? | Klassische Signaturen, sofern Releases überhaupt signiert werden. | Klassische Zertifikate zwischen seinen Teilen. | Überall hybrid: Ed25519 mit ML-DSA-87, X25519 mit ML-KEM-1024, und mehr Mauern auf höheren Schlüsselstufen. |

**Wann etwas anderes besser passt.** Wenn Sie einen großen Katalog fertiger Images brauchen, Hosts ohne Linux, einen verwalteten Clouddienst oder Software, die viele Firmen geprüft haben, bleiben Sie bei dem, was Sie haben. capsule ist jung, von einem einzigen Autor geschrieben und hatte kein unabhängiges Sicherheitsaudit. Es passt dort, wo Sie lieber beweisen, was läuft, als darauf zu vertrauen, dass es stimmt: regulierte Arbeitslasten, Releases, die zwei Unterschriften brauchen, und Hosts, die weiterarbeiten müssen, wenn nichts Zentrales erreichbar ist.

## In fünf Minuten zur laufenden Kapsel

Eine Zeile installiert das neueste Release: Sie wählt den Build für die Maschine, vergleicht ihn mit der SHA-256-Liste des Releases, installiert die Pakete, die capsule für seine Funktionen nutzt, und richtet es ein. Zum Aktualisieren erneut ausführen.

```sh
# installieren oder aktualisieren
curl -fsSL https://runcapsule.io/install.sh | sudo sh

# ein Signaturschlüssel: Hosts führen nur aus, was ein Schlüssel ihres Vertrauens versiegelt hat
capsule keygen dev
sudo cp dev.pub /etc/capsule/trust.d/

# eine Kapsel, aus einem beliebigen Root-Dateisystem
curl -LO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello

# versiegeln und ausführen
capsule seal -key dev.key hello
sudo capsule run hello
```

Lieber erst nachsehen? [Lesen Sie das Installationsskript](https://runcapsule.io/install.sh): Es ist kurz. Oder nehmen Sie das Archiv aus dem [neuesten Release](https://github.com/efops/capsule/releases/latest) und führen Sie `sudo sh dist/install.sh capsule` selbst aus. So entfernen Sie capsule und behalten Einstellungen und Daten: `curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove`. Unter Alpine nehmen Sie als root `wget -qO-` statt `curl -fsSL`.

## Häufige Fragen

### Was ist capsule?

capsule ist eine Laufzeitumgebung für Linux, die ein Programm erst nach drei Prüfungen startet: Es ist versiegelt (seit der Signatur hat sich nichts geändert), vertrauenswürdig (signiert mit einem Schlüssel, dem dieser Host vertraut) und erlaubt (die darin versiegelten Bedingungen sind erfüllt). Eine Kapsel ist ein einfaches Verzeichnis mit einem Manifest, einem Root-Dateisystem und einer Signatur. Es gibt keinen Daemon, kein Image-Format und keine Registry.

### Ist capsule eine Container-Laufzeitumgebung?

Es sperrt Programme mit denselben Kernel-Funktionen ein, die auch Container nutzen: eigene Namespaces für Prozesse, Mounts, Netz, IPC und Hostnamen, ein schreibgeschütztes Root-Dateisystem, keine Capabilities, eine Positivliste für Systemaufrufe und cgroup-Grenzen. Anders ist alles darum herum: Im Hintergrund läuft nichts, ein Release ist ein signiertes Verzeichnis und kein Image, und ein Host lehnt alles ab, was nicht versiegelt, vertrauenswürdig und erlaubt ist.

### Worin unterscheidet es sich von einer Engine, die Images ausführt, oder von einem Cluster-Orchestrator?

Eine Engine, die Images ausführt, startet, was man ihr gibt, und Signaturen sind eine Zugabe. Ein Cluster-Orchestrator braucht eine Control Plane, die laufen und geschützt werden muss. capsule hat weder das eine noch das andere: Die Prüfung liegt auf dem einzigen Weg, ein Programm zu starten, die Regeln gehören zu dem, was signiert ist, und Hosts platzieren und übernehmen Arbeit anhand einer signierten Datei und einer öffentlichen Zufallsquelle, ohne Scheduler und ohne Leader.

### Wie installiere ich capsule?

Mit einer Zeile auf dem Linux-Host: `curl -fsSL https://runcapsule.io/install.sh | sudo sh`. Unter Debian, Ubuntu, Fedora, der RHEL-Familie, openSUSE, Alpine und Arch Linux fügt sie das signierte Repository von capsule hinzu und installiert das Paket mit apt, dnf, yum, zypper oder apk, sodass capsule mit dem übrigen System aktualisiert wird. Auf anderen Distributionen lädt sie das Archiv des neuesten Releases und vergleicht es mit dessen SHA-256-Liste. Die Repositorys lassen sich auch [von Hand hinzufügen](https://runcapsule.io/de/docs/install/#with-your-package-manager-by-hand).

### Auf welchen Linux-Distributionen läuft es?

Alle Testreihen laufen auf Ubuntu 22.04, 24.04 und 26.04, Debian 12, Rocky Linux 9, Fedora 43, openSUSE Leap 15.6 und Alpine 3.23. Releases werden für x86-64 und arm64 gebaut. Es braucht Linux 5.11 oder neuer mit cgroup v2.

### Braucht capsule root?

Nein. Kapseln laufen in einem User-Namespace. Ein kleiner Helfer ergänzt, was nur root kann, etwa schnelle Tunnel, Volumes mit fester Größe und Ports unter 1024, für Mitglieder einer Gruppe und soweit der Operator es erlaubt. Das gilt auch auf Hosts ohne systemd wie Alpine: Dort gibt der Helfer der Kapsel eines Benutzers auch ihre cgroup.

### Hält der Linux-Kernel selbst eine Kapsel an ihrem Siegel fest?

Ja, wo das Dateisystem es kann. Jede Datei der Kopie, die ein Host ausführt, wird unter fs-verity gestellt, das seit 5.4 zu Linux gehört: Der Kernel verweigert dann jedes Schreiben in diese Dateien, auch das von root, und vergleicht jeden Block, den er von der Platte liest, mit einem Hash-Baum. Ein Start vergleicht die Prüfsummen, die der Kernel nennt, mit denen, die beim Abgleich der Kopie mit dem Siegel notiert wurden. Unter btrfs ist dafür nichts nötig; unter ext4 schaltet `sudo capsule guard on` die Funktion ein; unter XFS, das kein fs-verity hat, liegt jede Kapsel in einem eigenen kleinen ext4-Dateisystem. Ein Host kann alles ablehnen, was der Kernel nicht festhält. fs-verity schützt den Inhalt einer Datei, nicht den Ordner, in dem sie liegt: root kann weiterhin eine ganze Datei ersetzen, was der nächste Start bemerkt.

### Kann ich Software verwenden, die ich schon als Images paketiere?

capsule liest keine Image-Formate und lädt nichts aus Registrys. Eine Kapsel wird aus einem beliebigen Root-Dateisystem gebaut, als tar-Archiv oder Verzeichnis, zum Beispiel aus dem minimalen Root-Dateisystem einer Distribution, ergänzt um Ihr Programm, und kann in CUE beschrieben werden.

### Ist capsule bereit für Post-Quanten-Kryptografie?

Ja. Alles ist hybrid, ein klassisches Verfahren zusammen mit einem Post-Quanten-Verfahren, sodass ein Angreifer beide brechen muss: Ed25519 mit ML-DSA-87 für Signaturen und X25519 mit ML-KEM-1024 für das Verpacken von Schlüsseln und für Tunnel. Höhere Schlüsselstufen ergänzen SLH-DSA, ein gemeinsames Geheimnis und Classic McEliece.

### Ist capsule Open Source?

Der Quellcode ist unter der Functional Source License verfügbar: frei zu nutzen, zu ändern und auszuführen, aber nicht als konkurrierendes Produkt weiterzuverkaufen. Jede Version wird zwei Jahre nach ihrem Erscheinen Apache 2.0.

### Wurde capsule auditiert?

Nein. capsule ist jung, von einem einzigen Autor geschrieben und hatte kein unabhängiges Sicherheitsaudit. Seine Tests laufen vor jedem Release auf acht Linux-Distributionen, und für seine eigene Chiffre, die immer nur eine zweite Schicht über AES-256-GCM ist, gibt es eine offene Herausforderung für alle, die sie brechen wollen.

## Dokumentation

- [Anleitung](https://runcapsule.io/de/docs/guide/)
- [Installation](https://runcapsule.io/de/docs/install/)
- [Skalierung](https://runcapsule.io/de/docs/scaling/)
- [GPUs](https://runcapsule.io/de/docs/gpu/)
- [Agenten](https://runcapsule.io/de/docs/agent/)
- [Releases](https://runcapsule.io/docs/releases/) (English)
- [Befehle](https://runcapsule.io/de/docs/cli/)
- [Entwurfsreferenz](https://runcapsule.io/de/docs/design/)
- [Die Chiffre](https://runcapsule.io/de/docs/cipher/)
- [Versionen](https://runcapsule.io/versions/) (English)
- [Änderungsprotokoll](https://runcapsule.io/changelog/) (English)
- [Sicherheitsrichtlinie](https://runcapsule.io/de/security/)
