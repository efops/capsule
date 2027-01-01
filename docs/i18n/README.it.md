<!-- Made by tools/site/i18n.py from tools/site/i18n/it/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Português](README.pt.md) · [Español](README.es.md) · [Deutsch](README.de.md) · **Italiano**

> Questa è una traduzione. Fa fede il testo inglese. Non è ancora stata rivista da una persona madrelingua. [Le correzioni sono benvenute](https://github.com/efops/capsule/blob/main/tools/site/i18n/it/home.json). [La stessa pagina in inglese](https://runcapsule.io/).

**Si esegue solo ciò che avete approvato. Ogni esecuzione è registrata.**

capsule è un piccolo runtime per Linux, senza demone. Avvia un programma solo se è firmato da una chiave di cui vi fidate e rispetta le regole firmate con esso, e registra ogni esecuzione e ogni rifiuto.

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

[runcapsule.io/it](https://runcapsule.io/it/)

## Perché scegliere capsule

Per tre ragioni, in quest'ordine: è sicuro per come è costruito, c'è pochissimo da gestire e cresce con te in entrambe le direzioni.

### Sicuro per costruzione

- **Nulla parte senza controllo.** Un sigillo valido, un firmatario di cui questo host si fida e le condizioni sigillate all'interno. Non c'è altro modo di avviare un programma.
- **Le regole viaggiano con la release.** Due approvatori nominati, una finestra temporale, un elenco di host: tutto firmato, così nessuno le allenta in seguito.
- **Un registro che nessuno può modificare di nascosto.** Ogni esecuzione e ogni rifiuto, firmati e concatenati sull'host.
- **Il kernel mantiene ogni file conforme al sigillo** mentre il programma è in esecuzione, dove il file system lo permette.
- **Firme e scambio di chiavi post-quantistici.** Ognuno è uno schema classico insieme a uno post-quantistico, ed entrambi devono reggere.

### Semplice da gestire

- **Nulla da gestire.** Nessun demone, nessun registro, nessun piano di controllo, nessun cluster da aggiornare. Se non gira nulla, non gira nulla di capsule.
- **Una release è una directory.** Aprila, confrontala, copiala, tienila dove tieni già i tuoi file.
- **Una riga per installarlo**, da pacchetti firmati per nove distribuzioni, e funziona senza root.
- **Nessuna shell remota da sorvegliare.** Gli operatori firmano ordini da un insieme fisso; gli host li prelevano, li controllano e rispondono.
- **Non costa quasi nulla.** Circa 6 MB per capsula in esecuzione e da 17 a 50 ms per avviarne una.

### Scala in entrambe le direzioni

- **In verticale.** I limiti di memoria, CPU e processi cambiano su una capsula in esecuzione, e la memoria può crescere da sola prima di esaurirsi.
- **In orizzontale.** Le repliche si aggiungono sotto carico e si tolgono dopo, dietro una sola porta.
- **Tra più host.** Una flotta scala come un tutt'uno e subentra a un host guasto, senza scheduler e senza leader.
- **Il tetto è firmato.** Quanto può crescere una capsula fa parte del suo sigillo.

### In una grande azienda

- **Prove per un audit.** Ogni avvio è legato a una firma e a un registro firmato, e `capsule inspect` dice perché un host eseguirebbe o no una release.
- **La separazione dei compiti è nella release stessa**, non in una pipeline che qualcuno può modificare: non parte senza le approvazioni che indica.
- **Nessun nuovo sistema centrale da difendere.** Nulla custodisce le chiavi di tutte le macchine. Gli host prelevano ordini firmati e ciascuno decide per sé.
- **Gli host continuano a funzionare quando nulla di centrale è raggiungibile**: filiali, stabilimenti, reti isolate di proposito.
- **Pronto per i requisiti post-quantistici** già oggi, al livello standard più alto.

### In una startup

- **Nessun team di piattaforma.** Un binario, lo spazio di archiviazione che hai già e comandi che stanno in una pagina.
- **Lo stesso da una macchina a una flotta.** La capsula che hai eseguito su una macchina è quella che una flotta colloca e ripristina.
- **Un conto leggero.** Nessuna macchina per un piano di controllo e una sandbox dal costo non misurabile, su core tutti suoi.
- **La sicurezza che altrimenti aggiungeresti dopo** c'è dalla prima esecuzione: release firmate, una sandbox, un registro.
- **Libero da usare e da modificare.** Il codice sorgente è leggibile da tutti, e ogni versione diventa Apache 2.0 dopo due anni.

Che cosa non è: verificato da qualcuno di indipendente, maturo da anni o opera di molti. È giovane e scritto da un solo autore, e più sotto è detto dove è più adatto altro.

## Perché capsule e non il modo consueto

La maggior parte dei modi di eseguire software su Linux ha una di due forme: un motore che scarica ed esegue immagini, o un cluster con un piano di controllo. capsule non è né l'uno né l'altro.

[Sette domande, poste a tutti e tre](https://runcapsule.io/it/compare/)

## Cinque minuti per una capsula in esecuzione

Una riga installa l'ultima release: sceglie la build per la macchina, la confronta con l'elenco SHA-256 della release, installa i pacchetti usati dalle funzioni di capsule e configura il tutto. Eseguila di nuovo per aggiornare.

```sh
# installa o aggiorna
curl -fsSL https://runcapsule.io/install.sh | sudo sh

# una chiave di firma: gli host eseguono solo ciò che ha sigillato una chiave di cui si fidano
capsule keygen dev
sudo cp dev.pub /etc/capsule/trust.d/

# una capsula, da qualsiasi file system radice
curl -LO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello

# sigillala ed eseguila
capsule seal -key dev.key hello
sudo capsule run hello
```

Preferisci guardare prima? [Leggi l'installatore](https://runcapsule.io/install.sh): è breve. Oppure prendi l'archivio dall'[ultima release](https://github.com/efops/capsule/releases/latest) ed esegui tu stesso `sudo sh dist/install.sh capsule`. Per rimuovere capsule e tenere impostazioni e dati: `curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove`. Su Alpine usa `wget -qO-` al posto di `curl -fsSL`, come root.

## Domande frequenti

### Che cos'è capsule?

capsule è un ambiente di esecuzione per Linux che avvia un programma solo dopo tre controlli: è sigillato (nulla è cambiato da quando è stato firmato), attendibile (firmato da una chiave di cui questo host si fida) e consentito (le condizioni sigillate all'interno sono soddisfatte). Una capsula è una semplice directory con un manifesto, un file system radice e una firma. Non ci sono demoni, formati di immagine o registri.

### capsule è un ambiente di esecuzione per container?

Confina i programmi con le stesse funzioni del kernel usate dai container: propri spazi dei nomi per processi, mount, rete, IPC e nome host, un file system radice in sola lettura, nessuna capability, un elenco di chiamate di sistema consentite e limiti cgroup. A cambiare è tutto il resto: nulla gira in background, una release è una directory firmata e non un'immagine, e un host rifiuta tutto ciò che non è sigillato, attendibile e consentito.

### capsule ha bisogno di root?

No. Le capsule girano in uno spazio dei nomi utente. Un piccolo assistente aggiunge ciò che solo root può fare, come tunnel veloci, volumi di dimensione fissata e porte sotto la 1024, ai membri di un gruppo e fin dove l'operatore consente. Questo vale anche sugli host senza systemd, come Alpine: lì l'assistente dà anche alla capsula di un utente il suo cgroup.

### capsule è open source?

Il codice sorgente è disponibile con la Functional Source License: libero da usare, modificare ed eseguire, ma non da rivendere come prodotto concorrente. Ogni versione diventa Apache 2.0 due anni dopo l'uscita.

### capsule è stato sottoposto ad audit?

No. capsule è giovane, scritto da un solo autore, e non ha avuto un audit di sicurezza indipendente. I suoi test vengono eseguiti su otto distribuzioni Linux prima di ogni release, e il suo cifrario, che è sempre e solo un secondo strato sopra AES-256-GCM, ha una sfida aperta a chiunque voglia violarlo.

[Tutte le undici domande](https://runcapsule.io/it/questions/)

## Documentazione

- [Guida](https://runcapsule.io/it/docs/guide/)
- [Installazione](https://runcapsule.io/it/docs/install/)
- [Scalabilità](https://runcapsule.io/it/docs/scaling/)
- [GPU](https://runcapsule.io/it/docs/gpu/)
- [Agenti](https://runcapsule.io/it/docs/agent/)
- [Rilasci](https://runcapsule.io/docs/releases/) (English)
- [Comandi](https://runcapsule.io/it/docs/cli/)
- [Riferimento di progetto](https://runcapsule.io/it/docs/design/)
- [Il cifrario](https://runcapsule.io/it/docs/cipher/)
- [Versioni](https://runcapsule.io/versions/) (English)
- [Registro delle modifiche](https://runcapsule.io/changelog/) (English)
- [Politica di sicurezza](https://runcapsule.io/it/security/)
