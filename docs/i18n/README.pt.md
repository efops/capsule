<!-- Made by tools/site/i18n.py from tools/site/i18n/pt/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · **Português** · [Español](README.es.md) · [Deutsch](README.de.md) · [Italiano](README.it.md)

> Esta é uma tradução. O texto que vale é o inglês. Ela ainda não foi revisada por um falante nativo. [Correções são bem-vindas](https://github.com/efops/capsule/blob/main/tools/site/i18n/pt/home.json). [A mesma página em inglês](https://runcapsule.io/).

**Seus servidores Linux executam apenas o que você aprovou, e mantêm um registro assinado de cada execução.**

capsule não executa nada que não esteja selado, seja confiável e esteja permitido. Uma cápsula é um diretório comum: um manifesto, um sistema de arquivos raiz e uma assinatura sobre ambos. O host verifica os três antes que qualquer coisa inicie e depois confina o programa em um sandbox do kernel.

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

[runcapsule.io/pt](https://runcapsule.io/pt/)

## Por que escolher o capsule

Por três razões, nesta ordem: ele é seguro pela forma como é construído, há muito pouco para operar e ele cresce com você nas duas direções.

### Seguro por construção

- **Nada inicia sem verificação.** Um selo válido, um signatário em que este host confia e as condições seladas dentro. Não há outra forma de iniciar um programa.
- **As regras viajam com a versão.** Dois aprovadores nomeados, uma janela de tempo, uma lista de hosts: tudo assinado, e ninguém afrouxa depois.
- **Um registro que ninguém edita às escondidas.** Cada execução e cada recusa, assinadas e encadeadas no host.
- **O kernel mantém cada arquivo fiel ao selo** enquanto o programa executa, onde o sistema de arquivos permite.
- **Assinaturas e troca de chaves pós-quânticas.** Cada uma é um esquema clássico e um pós-quântico juntos, e ambos precisam valer.

### Simples de operar

- **Nada para operar.** Sem daemon, sem registro, sem plano de controle, sem cluster para atualizar. Se nada executa, nada do capsule executa.
- **Uma versão é um diretório.** Abra, compare, copie, guarde onde você já guarda arquivos.
- **Uma linha para instalar**, a partir de pacotes assinados para nove distribuições, e funciona sem root.
- **Nenhum shell remoto para proteger.** Os operadores assinam ordens de um conjunto fixo; os hosts as buscam, verificam e respondem.
- **Não custa quase nada.** Cerca de 6 MB por cápsula em execução e de 17 a 50 ms para iniciar uma.

### Escala nas duas direções

- **Para cima.** Os limites de memória, CPU e processos mudam em uma cápsula em execução, e a memória pode crescer sozinha antes de acabar.
- **Para os lados.** Réplicas são adicionadas sob carga e removidas depois, atrás de uma única porta.
- **Entre hosts.** Uma frota escala como uma unidade e assume o trabalho de um host que falha, sem escalonador e sem líder.
- **O teto é assinado.** Até onde uma cápsula pode crescer faz parte do seu selo.

### Em uma grande empresa

- **Evidência para uma auditoria.** Cada início está ligado a uma assinatura e a um registro assinado, e `capsule inspect` diz por que um host executaria ou não uma versão.
- **A separação de funções está na própria versão**, não em um pipeline que alguém pode editar: ela não inicia sem as aprovações que nomeia.
- **Nenhum sistema central novo para defender.** Nada guarda as chaves de todas as máquinas. Os hosts buscam ordens assinadas e cada um decide por si.
- **Os hosts continuam funcionando quando nada central pode ser alcançado**: filiais, fábricas, redes isoladas de propósito.
- **Pronto para os requisitos pós-quânticos** hoje, no nível padrão mais alto.

### Em uma startup

- **Sem equipe de plataforma.** Um binário, o armazenamento que você já tem e comandos que cabem em uma página.
- **O mesmo de uma máquina a uma frota.** A cápsula que você executou em uma máquina é a que uma frota posiciona e recupera.
- **Uma conta pequena.** Sem máquinas para um plano de controle e com uma sandbox cujo custo não dá para medir.
- **A segurança que você só acrescentaria depois** está lá desde a primeira execução: versões assinadas, uma sandbox, um registro.
- **Livre para usar e modificar.** O código-fonte pode ser lido por todos, e cada versão passa a Apache 2.0 após dois anos.

O que ele não é: auditado por alguém independente, antigo ou obra de muitos. É jovem e escrito por um único autor, e abaixo está dito onde outra coisa serve melhor.

## Por que capsule, e não o caminho habitual

A maioria das formas de executar software no Linux tem um de dois formatos: um motor que baixa e executa imagens, ou um cluster com plano de controle. O capsule não é nenhum dos dois. As mesmas perguntas, feitas aos três:

|  | Um motor que executa imagens | Um cluster com plano de controle | capsule |
| --- | --- | --- | --- |
| O que executa quando nada está em execução? | Muitas vezes um daemon, como root. Onde não há, ainda existem imagens e um registro. | Um plano de controle: um servidor de API, um armazenamento, um escalonador e um agente em cada máquina. | Nada. `capsule run` é o pai do programa e termina com ele. |
| O que decide que um programa pode iniciar? | Quem tiver acesso ao motor. As assinaturas são opcionais e verificadas por ferramentas separadas. | Regras de acesso no plano de controle e complementos de admissão que você instala e mantém. | O próprio host: um selo válido, um signatário em que ele confia e as condições seladas dentro. A verificação é a única entrada. |
| Onde ficam as regras de uma versão? | Fora dela: em pipelines e em hábitos. | Fora dela: em políticas que alguém pode mudar depois. | Dentro do que é assinado: aprovações de pessoas nomeadas, janelas de tempo, listas de hosts, número de execuções. Ninguém pode afrouxá-las depois. |
| O que é uma versão? | Camadas em um formato de imagem, baixadas por nome de um registro. | As mesmas imagens, com documentos que descrevem como executá-las. | Um diretório que você pode abrir, comparar e copiar, guardado onde você já guarda arquivos. |
| Quem distribui o trabalho entre as máquinas? | Ninguém; você acrescenta um orquestrador. | Um escalonador e um líder, que precisam ficar no ar e ser defendidos. | Cada host, por si: todos calculam o mesmo posicionamento a partir de um arquivo assinado e de um farol público de aleatoriedade, e assumem o trabalho por concessão. |
| O que você precisa operar? | O motor, um registro e, se quiser, ferramentas de assinatura. | Um cluster: suas atualizações, seus certificados e seu armazenamento. | Um binário estático e arquivos comuns. |
| O que resiste a um computador quântico? | Assinaturas clássicas, quando as versões são assinadas. | Certificados clássicos entre suas partes. | Híbrido em toda parte: Ed25519 com ML-DSA-87, X25519 com ML-KEM-1024, e mais muros nos níveis de chave superiores. |

**Quando outra coisa serve melhor.** Se você precisa de um grande catálogo de imagens prontas, de hosts que não sejam Linux, de um serviço gerenciado de nuvem ou de software que muitas empresas auditaram, use o que você tem. O capsule é jovem, escrito por um único autor, e não passou por uma auditoria de segurança independente. Ele serve onde você prefere provar o que está em execução a confiar que está certo: cargas reguladas, versões que precisam de duas assinaturas e hosts que devem continuar funcionando quando nada central pode ser alcançado.

## Cinco minutos até uma cápsula em execução

Uma linha instala a versão mais recente: escolhe o binário para a máquina, confere com a lista SHA-256 da versão, instala os pacotes que os recursos do capsule usam e configura tudo. Execute de novo para atualizar.

```sh
# instalar ou atualizar
curl -fsSL https://runcapsule.io/install.sh | sudo sh

# uma chave de assinatura: hosts só executam o que foi selado por uma chave em que confiam
capsule keygen dev
sudo cp dev.pub /etc/capsule/trust.d/

# uma cápsula, a partir de qualquer sistema de arquivos raiz
curl -LO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello

# selar e executar
capsule seal -key dev.key hello
sudo capsule run hello
```

Prefere olhar antes? [Leia o instalador](https://runcapsule.io/install.sh): é curto. Ou pegue o arquivo da [versão mais recente](https://github.com/efops/capsule/releases/latest) e execute você mesmo `sudo sh dist/install.sh capsule`. Para remover o capsule e manter suas configurações e dados: `curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove`. No Alpine, use `wget -qO-` no lugar de `curl -fsSL`, como root.

## Perguntas frequentes

### O que é o capsule?

O capsule é um ambiente de execução para Linux que só inicia um programa depois de três verificações: ele está selado (nada mudou desde a assinatura), é confiável (assinado por uma chave em que este host confia) e está permitido (as condições seladas dentro são atendidas). Uma cápsula é um diretório comum com um manifesto, um sistema de arquivos raiz e uma assinatura. Não há daemon, nem formato de imagem, nem registro.

### O capsule é um ambiente de execução de contêineres?

Ele confina programas com os mesmos recursos do kernel que os contêineres usam: namespaces próprios de processos, montagem, rede, IPC e nome de host, um sistema de arquivos raiz somente leitura, nenhuma capability, uma lista de chamadas de sistema permitidas e limites de cgroup. O que muda é tudo ao redor: nada executa em segundo plano, uma versão é um diretório assinado e não uma imagem, e um host recusa o que não estiver selado, for confiável e estiver permitido.

### Em que ele difere de um motor que executa imagens ou de um orquestrador de cluster?

Um motor que executa imagens inicia o que lhe entregarem, e a assinatura é um extra. Um orquestrador de cluster precisa de um plano de controle que deve ficar no ar e ser protegido. O capsule não tem nenhum dos dois: a verificação está no único caminho para iniciar um programa, as regras fazem parte do que é assinado, e os hosts posicionam e assumem o trabalho a partir de um arquivo assinado e de um farol público de aleatoriedade, sem escalonador e sem líder.

### Como instalo o capsule?

Com uma linha no host Linux: `curl -fsSL https://runcapsule.io/install.sh | sudo sh`. No Debian, Ubuntu, Fedora, família RHEL, openSUSE, Alpine e Arch Linux, ela adiciona o repositório assinado do capsule e instala o pacote com apt, dnf, yum, zypper ou apk, de modo que o capsule é atualizado com o resto do sistema. Em outras distribuições, ela baixa o arquivo da versão mais recente e o confere com a lista SHA-256 da versão. Os repositórios também podem ser [adicionados à mão](https://runcapsule.io/pt/docs/install/#with-your-package-manager-by-hand).

### Em quais distribuições Linux ele funciona?

Todas as suítes de testes são executadas no Ubuntu 22.04, 24.04 e 26.04, Debian 12, Rocky Linux 9, Fedora 43, openSUSE Leap 15.6 e Alpine 3.23. As versões são compiladas para x86-64 e arm64. É preciso Linux 5.11 ou mais recente com cgroup v2.

### O capsule precisa de root?

Não. As cápsulas executam em um namespace de usuário. Um pequeno auxiliar acrescenta o que só o root pode fazer, como túneis rápidos, volumes de tamanho definido e portas abaixo de 1024, aos membros de um grupo e até onde o operador permitir. Isso vale também em hosts sem systemd, como o Alpine: ali o auxiliar também dá à cápsula de um usuário o seu cgroup.

### O próprio kernel do Linux mantém uma cápsula fiel ao seu selo?

Sim, onde o sistema de arquivos permite. Cada arquivo da cópia que um host executa é colocado sob fs-verity, parte do Linux desde a 5.4: o kernel então recusa qualquer escrita nesses arquivos, inclusive do root, e confere cada bloco lido do disco com uma árvore de hashes. Um início compara os resumos que o kernel informa com os anotados quando a cópia foi conferida com o selo. No btrfs, nada é necessário; no ext4, `sudo capsule guard on` ativa o recurso; no XFS, que não tem fs-verity, cada cápsula é guardada em um pequeno sistema de arquivos ext4 próprio. Um host pode se recusar a executar o que o kernel não protege. O fs-verity protege o conteúdo de um arquivo, não a pasta em que ele está: o root ainda pode substituir um arquivo inteiro, e o próximo início percebe.

### Posso usar o software que já empacoto como imagens?

O capsule não lê formatos de imagem nem baixa de registros. Uma cápsula é construída a partir de qualquer sistema de arquivos raiz, como arquivo tar ou diretório, por exemplo o sistema raiz mínimo de uma distribuição com o seu programa adicionado, e pode ser declarada em CUE.

### O capsule está pronto para a criptografia pós-quântica?

Sim. Tudo é híbrido, um esquema clássico junto com um pós-quântico, então um atacante precisa quebrar os dois: Ed25519 com ML-DSA-87 para assinaturas e X25519 com ML-KEM-1024 para envolver chaves e para os túneis. Níveis de chave superiores acrescentam SLH-DSA, um segredo compartilhado e Classic McEliece.

### O capsule é open source?

Seu código-fonte está disponível sob a Functional Source License: livre para usar, modificar e executar, mas não para revender como produto concorrente. Cada versão passa a Apache 2.0 dois anos depois do lançamento.

### O capsule foi auditado?

Não. O capsule é jovem, escrito por um único autor, e não passou por uma auditoria de segurança independente. Seus testes são executados em oito distribuições Linux antes de cada versão, e sua cifra própria, que é sempre apenas uma segunda camada sobre AES-256-GCM, tem um desafio aberto para quem quiser quebrá-la.

## Documentação

- [Guia](https://runcapsule.io/pt/docs/guide/)
- [Instalação](https://runcapsule.io/pt/docs/install/)
- [Escala](https://runcapsule.io/pt/docs/scaling/)
- [GPUs](https://runcapsule.io/pt/docs/gpu/)
- [Agentes](https://runcapsule.io/pt/docs/agent/)
- [Versões](https://runcapsule.io/docs/releases/) (English)
- [Comandos](https://runcapsule.io/pt/docs/cli/)
- [Referência de design](https://runcapsule.io/pt/docs/design/)
- [A cifra](https://runcapsule.io/pt/docs/cipher/)
- [Versões](https://runcapsule.io/versions/) (English)
- [Registro de alterações](https://runcapsule.io/changelog/) (English)
- [Política de segurança](https://runcapsule.io/pt/security/)
