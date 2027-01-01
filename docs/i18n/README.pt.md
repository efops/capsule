<!-- Made by tools/site/i18n.py from tools/site/i18n/pt/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · **Português** · [Español](README.es.md) · [Deutsch](README.de.md) · [Italiano](README.it.md)

> Esta é uma tradução. O texto que vale é o inglês. Ela ainda não foi revisada por um falante nativo. [Correções são bem-vindas](https://github.com/efops/capsule/blob/main/tools/site/i18n/pt/home.json). [A mesma página em inglês](https://runcapsule.io/).

**Só executa o que você aprovou. Cada execução fica registrada.**

capsule é um pequeno runtime para Linux, sem daemon. Ele só inicia um programa se estiver assinado por uma chave em que você confia e cumprir as regras assinadas com ele, e registra cada execução e cada recusa.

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
- **Uma conta pequena.** Sem máquinas para um plano de controle e com uma sandbox cujo custo, em núcleos próprios, não dá para medir.
- **A segurança que você só acrescentaria depois** está lá desde a primeira execução: versões assinadas, uma sandbox, um registro.
- **Livre para usar e modificar.** O código-fonte pode ser lido por todos, e cada versão passa a Apache 2.0 após dois anos.

O que ele não é: auditado por alguém independente, antigo ou obra de muitos. É jovem e escrito por um único autor, e abaixo está dito onde outra coisa serve melhor.

## Por que capsule, e não o caminho habitual

A maioria das formas de executar software no Linux tem um de dois formatos: um motor que baixa e executa imagens, ou um cluster com plano de controle. O capsule não é nenhum dos dois.

[Sete perguntas, feitas aos três](https://runcapsule.io/pt/compare/)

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

### O capsule precisa de root?

Não. As cápsulas executam em um namespace de usuário. Um pequeno auxiliar acrescenta o que só o root pode fazer, como túneis rápidos, volumes de tamanho definido e portas abaixo de 1024, aos membros de um grupo e até onde o operador permitir. Isso vale também em hosts sem systemd, como o Alpine: ali o auxiliar também dá à cápsula de um usuário o seu cgroup.

### O capsule é open source?

Seu código-fonte está disponível sob a Functional Source License: livre para usar, modificar e executar, mas não para revender como produto concorrente. Cada versão passa a Apache 2.0 dois anos depois do lançamento.

### O capsule foi auditado?

Não. O capsule é jovem, escrito por um único autor, e não passou por uma auditoria de segurança independente. Seus testes são executados em oito distribuições Linux antes de cada versão, e sua cifra própria, que é sempre apenas uma segunda camada sobre AES-256-GCM, tem um desafio aberto para quem quiser quebrá-la.

[Todas as onze perguntas](https://runcapsule.io/pt/questions/)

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
