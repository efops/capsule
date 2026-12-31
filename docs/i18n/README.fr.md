<!-- Made by tools/site/i18n.py from tools/site/i18n/fr/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · **Français** · [Português](README.pt.md) · [Español](README.es.md) · [Deutsch](README.de.md) · [Italiano](README.it.md)

> Ceci est une traduction. Le texte anglais fait foi. Elle n'a pas encore été relue par une personne de langue maternelle. [Les corrections sont bienvenues](https://github.com/efops/capsule/blob/main/tools/site/i18n/fr/home.json). [La même page en anglais](https://runcapsule.io/).

**Vos serveurs Linux n'exécutent que ce que vous avez approuvé, et gardent une trace signée de chaque exécution.**

capsule n'exécute rien qui ne soit scellé, de confiance et autorisé. Une capsule est un simple répertoire : un manifeste, un système de fichiers racine et une signature sur les deux. L'hôte vérifie les trois avant que quoi que ce soit ne démarre, puis enferme le programme dans un bac à sable du noyau.

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

[runcapsule.io/fr](https://runcapsule.io/fr/)

## Pourquoi choisir capsule

Pour trois raisons, dans cet ordre : sa construction même la rend sûre, il y a très peu à exploiter, et elle grandit avec vous dans les deux sens.

### Sûre par construction

- **Rien ne démarre sans vérification.** Un sceau valide, un signataire auquel cet hôte fait confiance et les conditions scellées à l'intérieur. Il n'existe pas d'autre moyen de démarrer un programme.
- **Les règles voyagent avec la version.** Deux approbateurs nommés, une fenêtre de temps, une liste d'hôtes : elles sont signées, et personne ne les assouplit ensuite.
- **Un journal que personne ne peut modifier en douce.** Chaque exécution et chaque refus, signés et chaînés sur l'hôte.
- **Le noyau maintient chaque fichier conforme au sceau** pendant que le programme tourne, là où le système de fichiers le permet.
- **Signatures et échange de clés post-quantiques.** Chacun associe un schéma classique et un schéma post-quantique, et les deux doivent tenir.

### Simple à exploiter

- **Rien à exploiter.** Pas de démon, pas de registre, pas de plan de contrôle, pas de cluster à mettre à niveau. Si rien ne tourne, rien de capsule ne tourne.
- **Une version est un répertoire.** Ouvrez-le, comparez-le, copiez-le, gardez-le là où vous gardez déjà vos fichiers.
- **Une ligne pour l'installer**, à partir de paquets signés pour neuf distributions, et elle fonctionne sans root.
- **Pas de shell distant à protéger.** Les opérateurs signent des ordres d'un jeu fixe ; les hôtes vont les chercher, les vérifient et répondent.
- **Elle ne coûte presque rien.** Environ 6 Mo par capsule en cours d'exécution et de 17 à 50 ms pour en démarrer une.

### Grandit dans les deux sens

- **En hauteur.** Les limites de mémoire, de CPU et de processus changent sur une capsule en marche, et la mémoire peut croître d'elle-même avant d'être épuisée.
- **En largeur.** Des répliques sont ajoutées sous la charge et retirées ensuite, derrière un seul port.
- **Sur plusieurs hôtes.** Une flotte évolue d'un bloc et prend le relais d'un hôte défaillant, sans ordonnanceur ni leader.
- **Le plafond est signé.** Jusqu'où une capsule peut grandir fait partie de son sceau.

### Dans une grande entreprise

- **Des preuves pour un audit.** Chaque démarrage est lié à une signature et à un journal signé, et `capsule inspect` dit pourquoi un hôte exécuterait ou non une version.
- **La séparation des tâches est dans la version elle-même**, pas dans un pipeline que quelqu'un peut modifier : elle ne démarre pas sans les approbations qu'elle nomme.
- **Pas de nouveau système central à défendre.** Rien ne détient les clés de toutes les machines. Les hôtes vont chercher des ordres signés, et chacun décide pour lui-même.
- **Les hôtes continuent de fonctionner quand rien de central n'est joignable** : agences, usines, réseaux isolés volontairement.
- **Prête pour les exigences post-quantiques** dès aujourd'hui, au niveau standard le plus élevé.

### Dans une startup

- **Pas d'équipe plateforme.** Un binaire, le stockage que vous avez déjà et des commandes qui tiennent sur une page.
- **La même chose d'une machine à une flotte.** La capsule que vous avez exécutée sur une machine est celle qu'une flotte place et rétablit.
- **Une petite facture.** Pas de machines pour un plan de contrôle, et un bac à sable au coût trop faible pour être mesuré.
- **La sécurité que vous ajouteriez plus tard** est là dès la première exécution : versions signées, bac à sable, journal.
- **Libre d'utilisation et de modification.** Le code source est ouvert à la lecture, et chaque version passe sous Apache 2.0 après deux ans.

Ce qu'elle n'est pas : auditée par un tiers indépendant, ancienne ou l'œuvre de beaucoup. Elle est jeune et écrite par un seul auteur, et il est dit plus bas où autre chose convient mieux.

## Pourquoi capsule, et pas la voie habituelle

La plupart des façons d'exécuter des logiciels sous Linux ont l'une de deux formes : un moteur qui télécharge et exécute des images, ou un cluster avec un plan de contrôle. capsule n'est ni l'un ni l'autre. Les mêmes questions, posées aux trois :

|  | Un moteur qui exécute des images | Un cluster avec un plan de contrôle | capsule |
| --- | --- | --- | --- |
| Qu'est-ce qui tourne quand rien ne tourne ? | Souvent un démon, en root. Là où il n'y en a pas, il reste des images et un registre. | Un plan de contrôle : un serveur d'API, un stockage, un ordonnanceur et un agent sur chaque machine. | Rien. `capsule run` est le parent du programme et se termine avec lui. |
| Qu'est-ce qui décide qu'un programme peut démarrer ? | Quiconque a accès au moteur. Les signatures sont facultatives et vérifiées par des outils séparés. | Des règles d'accès dans le plan de contrôle, et des modules d'admission que vous installez et maintenez. | L'hôte lui-même : un sceau valide, un signataire auquel il fait confiance et les conditions scellées à l'intérieur. La vérification est la seule entrée. |
| Où se trouvent les règles d'une version ? | En dehors d'elle : dans des pipelines et des habitudes. | En dehors d'elle : dans des politiques que quelqu'un peut changer plus tard. | Dans ce qui est signé : approbations de personnes nommées, fenêtres de temps, listes d'hôtes, nombre d'exécutions. Personne ne peut les assouplir ensuite. |
| Qu'est-ce qu'une version ? | Des couches dans un format d'image, téléchargées par nom depuis un registre. | Les mêmes images, avec des documents qui décrivent comment les exécuter. | Un répertoire que vous pouvez ouvrir, comparer et copier, gardé là où vous gardez déjà vos fichiers. |
| Qui répartit le travail entre les machines ? | Personne ; vous ajoutez un orchestrateur. | Un ordonnanceur et un leader, qui doivent rester en service et être défendus. | Chaque hôte, seul : tous calculent le même placement à partir d'un fichier signé et d'une balise d'aléa publique, et prennent le relais par bail. |
| Que devez-vous exploiter ? | Le moteur, un registre et, si vous en voulez, des outils de signature. | Un cluster : ses mises à niveau, ses certificats et son stockage. | Un binaire statique et de simples fichiers. |
| Qu'est-ce qui résiste à un ordinateur quantique ? | Des signatures classiques, là où les versions sont signées. | Des certificats classiques entre ses parties. | De l'hybride partout : Ed25519 avec ML-DSA-87, X25519 avec ML-KEM-1024, et davantage de murs aux niveaux de clé supérieurs. |

**Quand autre chose convient mieux.** S'il vous faut un grand catalogue d'images prêtes à l'emploi, des hôtes qui ne sont pas sous Linux, un service géré par un cloud ou un logiciel que de nombreuses entreprises ont audité, gardez ce que vous avez. capsule est jeune, écrite par un seul auteur, et n'a pas fait l'objet d'un audit de sécurité indépendant. Elle convient là où vous préférez prouver ce qui tourne plutôt que de le croire correct : charges réglementées, versions qui exigent deux signatures, et hôtes qui doivent continuer de fonctionner quand rien de central n'est joignable.

## Cinq minutes jusqu'à une capsule en marche

Une ligne installe la dernière version : elle choisit le binaire pour la machine, le compare à la liste SHA-256 de la version, installe les paquets dont les fonctions de capsule se servent et configure le tout. Relancez-la pour mettre à niveau.

```sh
# installer ou mettre à niveau
curl -fsSL https://runcapsule.io/install.sh | sudo sh

# une clé de signature : un hôte n'exécute que ce qu'a scellé une clé de confiance
capsule keygen dev
sudo cp dev.pub /etc/capsule/trust.d/

# une capsule, à partir de n'importe quel système de fichiers racine
curl -LO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello

# la sceller, puis l'exécuter
capsule seal -key dev.key hello
sudo capsule run hello
```

Vous préférez regarder d'abord ? [Lisez l'installateur](https://runcapsule.io/install.sh) : il est court. Ou prenez l'archive de la [dernière version](https://github.com/efops/capsule/releases/latest) et lancez vous-même `sudo sh dist/install.sh capsule`. Pour retirer capsule en gardant vos réglages et vos données : `curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove`. Sur Alpine, utilisez `wget -qO-` à la place de `curl -fsSL`, en root.

## Questions fréquentes

### Qu'est-ce que capsule ?

capsule est un environnement d'exécution Linux qui ne démarre un programme qu'après trois vérifications : il est scellé (rien n'a changé depuis la signature), de confiance (signé par une clé à laquelle cet hôte fait confiance) et autorisé (les conditions scellées à l'intérieur sont remplies). Une capsule est un simple répertoire avec un manifeste, un système de fichiers racine et une signature. Il n'y a ni démon, ni format d'image, ni registre.

### capsule est-il un environnement d'exécution de conteneurs ?

Il confine les programmes avec les mêmes fonctions du noyau que les conteneurs : leurs propres espaces de noms de processus, de montage, de réseau, d'IPC et de nom d'hôte, un système de fichiers racine en lecture seule, aucune capability, une liste d'appels système autorisés et des limites cgroup. Ce qui diffère, c'est tout le reste : rien ne tourne en arrière-plan, une version est un répertoire signé et non une image, et un hôte refuse tout ce qui n'est pas scellé, de confiance et autorisé.

### En quoi est-ce différent d'un moteur qui exécute des images, ou d'un orchestrateur de cluster ?

Un moteur qui exécute des images démarre ce qu'on lui donne, et la signature est un supplément. Un orchestrateur de cluster a besoin d'un plan de contrôle qui doit rester en service et être protégé. capsule n'a ni l'un ni l'autre : la vérification est sur le seul chemin qui démarre un programme, les règles font partie de ce qui est signé, et les hôtes placent et reprennent le travail à partir d'un fichier signé et d'une balise d'aléa publique, sans ordonnanceur ni leader.

### Comment installer capsule ?

En une ligne sur l'hôte Linux : `curl -fsSL https://runcapsule.io/install.sh | sudo sh`. Sur Debian, Ubuntu, Fedora, la famille RHEL, openSUSE, Alpine et Arch Linux, elle ajoute le dépôt signé de capsule et installe le paquet avec apt, dnf, yum, zypper ou apk ; capsule est donc mise à niveau avec le reste du système. Sur les autres distributions, elle télécharge l'archive de la dernière version et la compare à sa liste SHA-256. Les dépôts peuvent aussi être [ajoutés à la main](https://runcapsule.io/fr/docs/install/#with-your-package-manager-by-hand).

### Sur quelles distributions Linux fonctionne-t-elle ?

Toutes les suites de tests sont exécutées sur Ubuntu 22.04, 24.04 et 26.04, Debian 12, Rocky Linux 9, Fedora 43, openSUSE Leap 15.6 et Alpine 3.23. Les versions sont construites pour x86-64 et arm64. Il faut Linux 5.11 ou plus récent avec cgroup v2.

### capsule a-t-elle besoin de root ?

Non. Les capsules tournent dans un espace de noms utilisateur. Un petit assistant ajoute ce que seul root peut faire, comme des tunnels rapides, des volumes de taille fixée et les ports inférieurs à 1024, aux membres d'un seul groupe et dans la mesure où l'opérateur le permet. Cela vaut aussi pour les hôtes sans systemd, comme Alpine : l'assistant y donne également son cgroup à la capsule d'un utilisateur.

### Le noyau Linux maintient-il lui-même une capsule conforme à son sceau ?

Oui, là où le système de fichiers le permet. Chaque fichier de la copie qu'exécute un hôte est placé sous fs-verity, qui fait partie de Linux depuis la version 5.4 : le noyau refuse alors toute écriture dans ces fichiers, même de root, et compare chaque bloc lu sur le disque à un arbre de hachage. Un démarrage compare les empreintes que donne le noyau à celles notées quand la copie a été vérifiée par rapport au sceau. Sur btrfs, rien à faire ; sur ext4, `sudo capsule guard on` active la fonction ; sur XFS, qui n'a pas fs-verity, chaque capsule est gardée dans un petit système de fichiers ext4 à elle. Un hôte peut refuser d'exécuter tout ce que le noyau ne protège pas. fs-verity protège le contenu d'un fichier, pas le dossier où il se trouve : root peut toujours remplacer un fichier entier, ce que le démarrage suivant remarque.

### Puis-je utiliser les logiciels que je publie déjà sous forme d'images ?

capsule ne lit pas les formats d'image et ne télécharge rien depuis des registres. Une capsule se construit à partir de n'importe quel système de fichiers racine, en archive tar ou en répertoire, par exemple le système racine minimal d'une distribution auquel votre programme est ajouté, et peut être déclarée en CUE.

### capsule est-elle prête pour la cryptographie post-quantique ?

Oui. Tout est hybride, un schéma classique avec un schéma post-quantique, si bien qu'un attaquant doit casser les deux : Ed25519 avec ML-DSA-87 pour les signatures, et X25519 avec ML-KEM-1024 pour envelopper les clés et pour les tunnels. Les niveaux de clé supérieurs ajoutent SLH-DSA, un secret partagé et Classic McEliece.

### capsule est-elle open source ?

Son code source est disponible sous la Functional Source License : on peut librement l'utiliser, le modifier et l'exécuter, mais pas le revendre comme produit concurrent. Chaque version passe sous Apache 2.0 deux ans après sa sortie.

### capsule a-t-elle été auditée ?

Non. capsule est jeune, écrite par un seul auteur, et n'a pas fait l'objet d'un audit de sécurité indépendant. Ses tests sont exécutés sur huit distributions Linux avant chaque version, et son propre chiffrement, qui n'est jamais qu'une seconde couche sur AES-256-GCM, fait l'objet d'un défi ouvert à quiconque veut le casser.

## Documentation

- [Guide](https://runcapsule.io/fr/docs/guide/)
- [Installation](https://runcapsule.io/fr/docs/install/)
- [Mise à l'échelle](https://runcapsule.io/fr/docs/scaling/)
- [GPU](https://runcapsule.io/fr/docs/gpu/)
- [Agents](https://runcapsule.io/fr/docs/agent/)
- [Versions](https://runcapsule.io/docs/releases/) (English)
- [Commandes](https://runcapsule.io/fr/docs/cli/)
- [Référence de conception](https://runcapsule.io/fr/docs/design/)
- [Le chiffre](https://runcapsule.io/fr/docs/cipher/)
- [Versions](https://runcapsule.io/versions/) (English)
- [Journal des modifications](https://runcapsule.io/changelog/) (English)
- [Politique de sécurité](https://runcapsule.io/fr/security/)
