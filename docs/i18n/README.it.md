<!-- Made by tools/site/i18n.py from tools/site/i18n/it/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Português](README.pt.md) · [Español](README.es.md) · [Deutsch](README.de.md) · **Italiano**

> Questa è una traduzione. Fa fede il testo inglese. Non è ancora stata rivista da una persona madrelingua. [Le correzioni sono benvenute](https://github.com/efops/capsule/blob/main/tools/site/i18n/it/home.json). [La stessa pagina in inglese](https://runcapsule.io/).

**I vostri server Linux eseguono solo ciò che avete approvato, e tengono una traccia firmata di ogni esecuzione.**

capsule non esegue nulla che non sia sigillato, fidato e permesso. Una capsula è una semplice directory: un manifest, un filesystem radice e una firma su entrambi. L'host controlla tutti e tre prima che qualcosa parta, poi confina il programma in una sandbox del kernel.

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
- **Un conto leggero.** Nessuna macchina per un piano di controllo e una sandbox dal costo non misurabile.
- **La sicurezza che altrimenti aggiungeresti dopo** c'è dalla prima esecuzione: release firmate, una sandbox, un registro.
- **Libero da usare e da modificare.** Il codice sorgente è leggibile da tutti, e ogni versione diventa Apache 2.0 dopo due anni.

Che cosa non è: verificato da qualcuno di indipendente, maturo da anni o opera di molti. È giovane e scritto da un solo autore, e più sotto è detto dove è più adatto altro.

## Perché capsule e non il modo consueto

La maggior parte dei modi di eseguire software su Linux ha una di due forme: un motore che scarica ed esegue immagini, o un cluster con un piano di controllo. capsule non è né l'uno né l'altro. Le stesse domande, poste a tutti e tre:

|  | Un motore che esegue immagini | Un cluster con un piano di controllo | capsule |
| --- | --- | --- | --- |
| Che cosa è in esecuzione quando non è in esecuzione nulla? | Spesso un demone, come root. Dove non c'è, restano comunque immagini e un registro. | Un piano di controllo: un server API, un archivio, uno scheduler e un agente su ogni macchina. | Nulla. `capsule run` è il padre del programma e termina con esso. |
| Che cosa decide se un programma può partire? | Chiunque possa raggiungere il motore. Le firme sono facoltative e controllate da strumenti separati. | Regole di accesso nel piano di controllo e componenti di ammissione che installi e mantieni. | L'host stesso: un sigillo valido, un firmatario di cui si fida e le condizioni sigillate all'interno. Il controllo è l'unico ingresso. |
| Dove stanno le regole di una release? | Al di fuori: nelle pipeline e nelle abitudini. | Al di fuori: in criteri che qualcuno può cambiare in seguito. | Dentro ciò che è firmato: approvazioni di persone nominate, finestre temporali, elenchi di host, numero di esecuzioni. Nessuno può allentarle in seguito. |
| Che cos'è una release? | Strati in un formato di immagine, scaricati per nome da un registro. | Le stesse immagini, con documenti che descrivono come eseguirle. | Una directory che puoi aprire, confrontare e copiare, tenuta dove tieni già i tuoi file. |
| Chi distribuisce il lavoro tra le macchine? | Nessuno; aggiungi un orchestratore. | Uno scheduler e un leader, che devono restare attivi ed essere difesi. | Ogni host da sé: tutti calcolano la stessa collocazione da un file firmato e da una fonte pubblica di casualità, e subentrano tramite lease. |
| Che cosa devi gestire? | Il motore, un registro e, se li vuoi, strumenti di firma. | Un cluster: i suoi aggiornamenti, i suoi certificati e il suo archivio. | Un binario statico e semplici file. |
| Che cosa resiste a un computer quantistico? | Firme classiche, dove le release vengono firmate. | Certificati classici tra le sue parti. | Ibrido ovunque: Ed25519 con ML-DSA-87, X25519 con ML-KEM-1024, e altri muri ai livelli di chiave superiori. |

**Quando è più adatto altro.** Se ti serve un grande catalogo di immagini pronte, host che non siano Linux, un servizio gestito da un cloud o software che molte aziende hanno verificato, usa quello che hai. capsule è giovane, scritto da un solo autore, e non ha avuto un audit di sicurezza indipendente. È adatto dove preferisci dimostrare che cosa è in esecuzione anziché fidarti che sia giusto: carichi regolamentati, release che richiedono due firme e host che devono continuare a funzionare quando nulla di centrale è raggiungibile.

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

### In che cosa è diverso da un motore che esegue immagini o da un orchestratore di cluster?

Un motore che esegue immagini avvia qualunque cosa gli venga data, e la firma è un extra. Un orchestratore di cluster ha bisogno di un piano di controllo che deve restare attivo ed essere protetto. capsule non ha né l'uno né l'altro: il controllo è sull'unica strada per avviare un programma, le regole fanno parte di ciò che è firmato, e gli host collocano e rilevano il lavoro da un file firmato e da una fonte pubblica di casualità, senza scheduler e senza leader.

### Come installo capsule?

Con una riga sull'host Linux: `curl -fsSL https://runcapsule.io/install.sh | sudo sh`. Su Debian, Ubuntu, Fedora, la famiglia RHEL, openSUSE, Alpine e Arch Linux aggiunge il repository firmato di capsule e installa il pacchetto con apt, dnf, yum, zypper o apk, così capsule si aggiorna con il resto del sistema. Su altre distribuzioni scarica l'archivio dell'ultima release e lo confronta con il suo elenco SHA-256. I repository si possono anche [aggiungere a mano](https://runcapsule.io/it/docs/install/#with-your-package-manager-by-hand).

### Su quali distribuzioni Linux funziona?

Tutte le suite di test vengono eseguite su Ubuntu 22.04, 24.04 e 26.04, Debian 12, Rocky Linux 9, Fedora 43, openSUSE Leap 15.6 e Alpine 3.23. Le release sono compilate per x86-64 e arm64. Serve Linux 5.11 o successivo con cgroup v2.

### capsule ha bisogno di root?

No. Le capsule girano in uno spazio dei nomi utente. Un piccolo assistente aggiunge ciò che solo root può fare, come tunnel veloci, volumi di dimensione fissata e porte sotto la 1024, ai membri di un gruppo e fin dove l'operatore consente. Questo vale anche sugli host senza systemd, come Alpine: lì l'assistente dà anche alla capsula di un utente il suo cgroup.

### È il kernel Linux stesso a mantenere una capsula conforme al suo sigillo?

Sì, dove il file system lo permette. Ogni file della copia che un host esegue è posto sotto fs-verity, parte di Linux dalla 5.4: il kernel rifiuta allora qualsiasi scrittura in quei file, anche quelle di root, e confronta ogni blocco letto dal disco con un albero di hash. Un avvio confronta i digest indicati dal kernel con quelli annotati quando la copia è stata verificata rispetto al sigillo. Su btrfs non serve nulla; su ext4, `sudo capsule guard on` attiva la funzione; su XFS, che non ha fs-verity, ogni capsula è tenuta in un proprio piccolo file system ext4. Un host può rifiutare di eseguire tutto ciò che il kernel non protegge. fs-verity protegge il contenuto di un file, non la cartella in cui si trova: root può ancora sostituire un intero file, e l'avvio successivo se ne accorge.

### Posso usare il software che già pacchettizzo come immagini?

capsule non legge formati di immagine e non scarica da registri. Una capsula si costruisce da qualsiasi file system radice, come archivio tar o directory, per esempio il file system radice minimo di una distribuzione con il tuo programma aggiunto, e può essere dichiarata in CUE.

### capsule è pronto per la crittografia post-quantistica?

Sì. Tutto è ibrido, uno schema classico insieme a uno post-quantistico, quindi un attaccante deve violarli entrambi: Ed25519 con ML-DSA-87 per le firme e X25519 con ML-KEM-1024 per avvolgere le chiavi e per i tunnel. I livelli di chiave superiori aggiungono SLH-DSA, un segreto condiviso e Classic McEliece.

### capsule è open source?

Il codice sorgente è disponibile con la Functional Source License: libero da usare, modificare ed eseguire, ma non da rivendere come prodotto concorrente. Ogni versione diventa Apache 2.0 due anni dopo l'uscita.

### capsule è stato sottoposto ad audit?

No. capsule è giovane, scritto da un solo autore, e non ha avuto un audit di sicurezza indipendente. I suoi test vengono eseguiti su otto distribuzioni Linux prima di ogni release, e il suo cifrario, che è sempre e solo un secondo strato sopra AES-256-GCM, ha una sfida aperta a chiunque voglia violarlo.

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
