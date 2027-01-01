<!-- Made by tools/site/i18n.py from tools/site/i18n/de/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Português](README.pt.md) · [Español](README.es.md) · **Deutsch** · [Italiano](README.it.md)

> Dies ist eine Übersetzung. Maßgeblich ist der englische Text. Sie wurde noch nicht von einer Person mit Deutsch als Muttersprache geprüft. [Korrekturen sind willkommen](https://github.com/efops/capsule/blob/main/tools/site/i18n/de/home.json). [Dieselbe Seite auf Englisch](https://runcapsule.io/).

**Es läuft nur, was Sie freigegeben haben. Jede Ausführung ist belegt.**

capsule ist eine kleine Linux-Laufzeitumgebung ohne Daemon. Sie startet ein Programm nur, wenn es mit einem Schlüssel signiert ist, dem Sie vertrauen, und die mitsignierten Regeln erfüllt, und sie hält jede Ausführung und jede Ablehnung fest.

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
- **Eine kleine Rechnung.** Keine Maschinen für eine Control Plane und eine Sandbox, deren Kosten auf eigenen Kernen nicht messbar sind.
- **Sicherheit, die Sie sonst später nachrüsten**, ist vom ersten Lauf an da: signierte Releases, eine Sandbox, ein Protokoll.
- **Frei zu nutzen und zu ändern.** Der Quellcode ist für alle lesbar, und jede Version wird nach zwei Jahren Apache 2.0.

Was es nicht ist: unabhängig geprüft, alt oder das Werk vieler. Es ist jung und von einem einzigen Autor geschrieben, und weiter unten steht, wo etwas anderes besser passt.

## Warum capsule und nicht der übliche Weg

Die meisten Wege, unter Linux Software auszuführen, haben eine von zwei Formen: eine Engine, die Images lädt und ausführt, oder ein Cluster mit einer Control Plane. capsule ist keines von beiden.

[Sieben Fragen an alle drei](https://runcapsule.io/de/compare/)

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

### Braucht capsule root?

Nein. Kapseln laufen in einem User-Namespace. Ein kleiner Helfer ergänzt, was nur root kann, etwa schnelle Tunnel, Volumes mit fester Größe und Ports unter 1024, für Mitglieder einer Gruppe und soweit der Operator es erlaubt. Das gilt auch auf Hosts ohne systemd wie Alpine: Dort gibt der Helfer der Kapsel eines Benutzers auch ihre cgroup.

### Ist capsule Open Source?

Der Quellcode ist unter der Functional Source License verfügbar: frei zu nutzen, zu ändern und auszuführen, aber nicht als konkurrierendes Produkt weiterzuverkaufen. Jede Version wird zwei Jahre nach ihrem Erscheinen Apache 2.0.

### Wurde capsule auditiert?

Nein. capsule ist jung, von einem einzigen Autor geschrieben und hatte kein unabhängiges Sicherheitsaudit. Seine Tests laufen vor jedem Release auf acht Linux-Distributionen, und für seine eigene Chiffre, die immer nur eine zweite Schicht über AES-256-GCM ist, gibt es eine offene Herausforderung für alle, die sie brechen wollen.

[Alle elf Fragen](https://runcapsule.io/de/questions/)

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
