<!-- Made by tools/site/i18n.py from tools/site/i18n/es/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Português](README.pt.md) · **Español** · [Deutsch](README.de.md) · [Italiano](README.it.md)

> Esto es una traducción. El texto que vale es el inglés. Todavía no la ha revisado una persona nativa. [Se agradecen las correcciones](https://github.com/efops/capsule/blob/main/tools/site/i18n/es/home.json). [La misma página en inglés](https://runcapsule.io/).

**Sus servidores Linux solo ejecutan lo que usted ha aprobado, y guardan un registro firmado de cada ejecución.**

capsule no ejecuta nada que no esté sellado, sea de confianza y esté permitido. Una cápsula es un directorio corriente: un manifiesto, un sistema de archivos raíz y una firma sobre ambos. El host comprueba los tres antes de que nada arranque y luego confina el programa en un sandbox del kernel.

```sh
curl -fsSL https://runcapsule.io/install.sh | sudo sh
```

[runcapsule.io/es](https://runcapsule.io/es/)

## Por qué elegir capsule

Por tres razones, en este orden: es seguro por la forma en que está construido, hay muy poco que operar y crece contigo en ambas direcciones.

### Seguro por construcción

- **Nada arranca sin comprobarse.** Un sello válido, un firmante en quien este host confía y las condiciones selladas dentro. No hay otra forma de arrancar un programa.
- **Las reglas viajan con la versión.** Dos aprobadores con nombre, una ventana de tiempo, una lista de hosts: van firmadas, así que nadie las relaja después.
- **Un registro que nadie puede editar a escondidas.** Cada ejecución y cada rechazo, firmados y encadenados en el host.
- **El kernel mantiene cada archivo fiel al sello** mientras el programa se ejecuta, allí donde el sistema de archivos puede.
- **Firmas e intercambio de claves poscuánticos.** Cada uno es un esquema clásico y otro poscuántico juntos, y ambos deben cumplirse.

### Sencillo de operar

- **Nada que operar.** Sin demonio, sin registro, sin plano de control, sin clúster que actualizar. Si no se ejecuta nada, no se ejecuta nada de capsule.
- **Una versión es un directorio.** Ábrelo, compáralo, cópialo, guárdalo donde ya guardas tus archivos.
- **Una línea para instalar**, desde paquetes firmados para nueve distribuciones, y funciona sin root.
- **Ninguna shell remota que proteger.** Los operadores firman órdenes de un conjunto fijo; los hosts las recogen, las comprueban y responden.
- **No cuesta casi nada.** Unos 6 MB por cápsula en ejecución y de 17 a 50 ms para arrancar una.

### Escala en ambas direcciones

- **En vertical.** Los límites de memoria, CPU y procesos cambian en una cápsula en marcha, y la memoria puede crecer sola antes de agotarse.
- **En horizontal.** Se añaden réplicas con la carga y se retiran después, detrás de un solo puerto.
- **Entre hosts.** Una flota escala como una unidad y asume el trabajo de un host que falla, sin planificador ni líder.
- **El techo va firmado.** Hasta dónde puede crecer una cápsula forma parte de su sello.

### En una gran empresa

- **Pruebas para una auditoría.** Cada arranque está ligado a una firma y a un registro firmado, y `capsule inspect` dice por qué un host ejecutaría o no una versión.
- **La separación de funciones está en la propia versión**, no en un pipeline que alguien puede editar: no arranca sin las aprobaciones que nombra.
- **Ningún sistema central nuevo que defender.** Nada guarda las claves de todas las máquinas. Los hosts recogen órdenes firmadas y cada uno decide por sí mismo.
- **Los hosts siguen funcionando cuando no se alcanza nada central**: sucursales, plantas, redes aisladas a propósito.
- **Listo para los requisitos poscuánticos** hoy mismo, en el nivel estándar más alto.

### En una startup

- **Sin equipo de plataforma.** Un binario, el almacenamiento que ya tienes y comandos que caben en una página.
- **Lo mismo de una máquina a una flota.** La cápsula que ejecutaste en una máquina es la que una flota coloca y recupera.
- **Una factura pequeña.** Sin máquinas para un plano de control y con un sandbox cuyo coste no se puede medir.
- **La seguridad que de otro modo añadirías después** está desde la primera ejecución: versiones firmadas, un sandbox, un registro.
- **Libre de usar y de cambiar.** El código fuente se puede leer y cada versión pasa a Apache 2.0 a los dos años.

Lo que no es: ni auditado por nadie independiente, ni veterano, ni obra de muchos. Es joven y lo ha escrito un solo autor, y más abajo se dice dónde encaja mejor otra cosa.

## Por qué capsule y no lo habitual

La mayoría de las formas de ejecutar software en Linux son de dos tipos: un motor que descarga y ejecuta imágenes, o un clúster con un plano de control. capsule no es ninguna de las dos. Las mismas preguntas, a las tres:

|  | Un motor que ejecuta imágenes | Un clúster con plano de control | capsule |
| --- | --- | --- | --- |
| ¿Qué se ejecuta cuando no se ejecuta nada? | A menudo un demonio, como root. Donde no lo hay, sigue habiendo imágenes y un registro. | Un plano de control: un servidor de API, un almacén, un planificador y un agente en cada máquina. | Nada. `capsule run` es el padre del programa y termina con él. |
| ¿Qué decide que un programa puede arrancar? | Quien tenga acceso al motor. Las firmas son opcionales y las comprueban herramientas aparte. | Las reglas de acceso del plano de control y los complementos de admisión que instalas y mantienes. | El propio host: un sello válido, un firmante en quien confía y las condiciones selladas dentro. La comprobación es la única entrada. |
| ¿Dónde viven las reglas de una versión? | Fuera de ella: en los pipelines y en las costumbres. | Fuera de ella: en políticas que alguien puede cambiar después. | Dentro de lo firmado: aprobaciones de personas con nombre, ventanas de tiempo, listas de hosts, número de ejecuciones. Nadie puede relajarlas después. |
| ¿Qué es una versión? | Capas en un formato de imagen, descargadas por nombre de un registro. | Las mismas imágenes, con documentos que describen cómo ejecutarlas. | Un directorio que puedes abrir, comparar y copiar, guardado donde ya guardas tus archivos. |
| ¿Quién reparte el trabajo entre máquinas? | Nadie; añades un orquestador. | Un planificador y un líder, que deben seguir en pie y hay que defender. | Cada host por sí mismo: todos calculan la misma colocación a partir de un archivo firmado y una baliza pública de aleatoriedad, y toman el relevo mediante una concesión. |
| ¿Qué tienes que operar? | El motor, un registro y, si las quieres, herramientas de firma. | Un clúster: sus actualizaciones, sus certificados y su almacén. | Un binario estático y archivos corrientes. |
| ¿Qué resiste a un ordenador cuántico? | Firmas clásicas, allí donde las versiones se firman. | Certificados clásicos entre sus partes. | Híbrido en todas partes: Ed25519 con ML-DSA-87, X25519 con ML-KEM-1024, y más muros en los niveles de clave superiores. |

**Cuándo encaja mejor otra cosa.** Si necesitas un gran catálogo de imágenes listas para usar, hosts que no sean Linux, un servicio gestionado de una nube o software que muchas empresas hayan auditado, usa lo que tienes. capsule es joven, lo ha escrito un solo autor y no ha pasado una auditoría de seguridad independiente. Encaja donde prefieres demostrar qué se ejecuta a confiar en que es correcto: cargas de trabajo reguladas, versiones que necesitan dos firmas y hosts que deben seguir funcionando cuando no se alcanza nada central.

## Cinco minutos hasta una cápsula en marcha

Una línea instala la última versión: elige la compilación para la máquina, la coteja con la lista SHA-256 de la versión, instala los paquetes que usan las funciones de capsule y lo deja configurado. Vuelve a ejecutarla para actualizar.

```sh
# instalar o actualizar
curl -fsSL https://runcapsule.io/install.sh | sudo sh

# una clave de firma: los hosts solo ejecutan lo sellado por una clave en la que confían
capsule keygen dev
sudo cp dev.pub /etc/capsule/trust.d/

# una cápsula, a partir de cualquier sistema de archivos raíz
curl -LO https://dl-cdn.alpinelinux.org/alpine/v3.20/releases/x86_64/alpine-minirootfs-3.20.3-x86_64.tar.gz
capsule init -rootfs alpine-minirootfs-3.20.3-x86_64.tar.gz hello

# séllala y ejecútala
capsule seal -key dev.key hello
sudo capsule run hello
```

¿Prefieres mirar antes? [Lee el instalador](https://runcapsule.io/install.sh): es corto. O toma el archivo de la [última versión](https://github.com/efops/capsule/releases/latest) y ejecuta tú mismo `sudo sh dist/install.sh capsule`. Para quitar capsule y conservar tus ajustes y datos: `curl -fsSL https://runcapsule.io/install.sh | sudo sh -s -- remove`. En Alpine, usa `wget -qO-` en lugar de `curl -fsSL`, como root.

## Preguntas frecuentes

### ¿Qué es capsule?

capsule es un entorno de ejecución para Linux que arranca un programa solo tras tres comprobaciones: está sellado (nada cambió desde que se firmó), es de confianza (lo firmó una clave en la que confía este host) y está permitido (se cumplen las condiciones selladas dentro). Una cápsula es un directorio corriente con un manifiesto, un sistema de archivos raíz y una firma. No hay demonio, ni formato de imagen, ni registro.

### ¿Es capsule un entorno de ejecución de contenedores?

Confina los programas con las mismas funciones del kernel que usan los contenedores: sus propios espacios de nombres de procesos, montaje, red, IPC y nombre de host, un sistema de archivos raíz de solo lectura, ninguna capability, una lista de llamadas al sistema permitidas y límites de cgroup. Lo que cambia es todo lo demás: nada se ejecuta en segundo plano, una versión es un directorio firmado y no una imagen, y un host rechaza lo que no esté sellado, sea de confianza y esté permitido.

### ¿En qué se diferencia de un motor que ejecuta imágenes o de un orquestador de clústeres?

Un motor que ejecuta imágenes arranca lo que le den, y la firma es un extra. Un orquestador de clústeres necesita un plano de control que debe seguir en pie y protegerse. capsule no tiene ninguna de las dos cosas: la comprobación está en el único camino para arrancar un programa, las reglas forman parte de lo firmado, y los hosts colocan y relevan el trabajo a partir de un archivo firmado y una baliza pública de aleatoriedad, sin planificador ni líder.

### ¿Cómo instalo capsule?

Con una línea en el host Linux: `curl -fsSL https://runcapsule.io/install.sh | sudo sh`. En Debian, Ubuntu, Fedora, la familia RHEL, openSUSE, Alpine y Arch Linux añade el repositorio firmado de capsule e instala el paquete con apt, dnf, yum, zypper o apk, de modo que capsule se actualiza con el resto del sistema. En otras distribuciones descarga el archivo de la última versión y lo coteja con su lista SHA-256. Los repositorios también se pueden [añadir a mano](https://runcapsule.io/es/docs/install/#with-your-package-manager-by-hand).

### ¿En qué distribuciones de Linux funciona?

Todas las suites de pruebas se ejecutan en Ubuntu 22.04, 24.04 y 26.04, Debian 12, Rocky Linux 9, Fedora 43, openSUSE Leap 15.6 y Alpine 3.23. Las versiones se compilan para x86-64 y arm64. Necesita Linux 5.11 o posterior con cgroup v2.

### ¿Necesita capsule root?

No. Las cápsulas se ejecutan en un espacio de nombres de usuario. Un pequeño ayudante añade lo que solo root puede hacer, como túneles rápidos, volúmenes con tamaño fijado y puertos por debajo de 1024, a los miembros de un grupo y hasta donde permita el operador. Eso vale también en hosts sin systemd, como Alpine: allí el ayudante también da su cgroup a la cápsula de un usuario.

### ¿El propio kernel de Linux mantiene una cápsula fiel a su sello?

Sí, allí donde el sistema de archivos puede. Cada archivo de la copia que ejecuta un host queda bajo fs-verity, parte de Linux desde la 5.4: el kernel rechaza entonces cualquier escritura en esos archivos, incluidas las de root, y coteja cada bloque que lee del disco con un árbol de hashes. Un arranque compara los resúmenes que da el kernel con los anotados cuando la copia se leyó contra el sello. En btrfs no hace falta nada; en ext4, `sudo capsule guard on` activa la función; en XFS, que no tiene fs-verity, cada cápsula se guarda en un pequeño sistema de archivos ext4 propio. Un host puede negarse a ejecutar lo que el kernel no protege. fs-verity protege el contenido de un archivo, no la carpeta en la que está: root aún puede sustituir un archivo entero, y el siguiente arranque lo detecta.

### ¿Puedo usar el software que ya empaqueto como imágenes?

capsule no lee formatos de imagen ni descarga de registros. Una cápsula se construye a partir de cualquier sistema de archivos raíz, como archivo tar o como directorio, por ejemplo el sistema raíz mínimo de una distribución con tu programa añadido, y se puede declarar en CUE.

### ¿Está capsule preparado para la criptografía poscuántica?

Sí. Todo es híbrido, un esquema clásico junto con uno poscuántico, así que un atacante debe romper ambos: Ed25519 con ML-DSA-87 para las firmas y X25519 con ML-KEM-1024 para envolver claves y para los túneles. Los niveles de clave superiores añaden SLH-DSA, un secreto compartido y Classic McEliece.

### ¿Es capsule de código abierto?

Su código fuente está disponible bajo la Functional Source License: se puede usar, cambiar y ejecutar libremente, pero no revender como producto competidor. Cada versión pasa a Apache 2.0 dos años después de publicarse.

### ¿Se ha auditado capsule?

No. capsule es joven, lo ha escrito un solo autor y no ha pasado una auditoría de seguridad independiente. Sus pruebas se ejecutan en ocho distribuciones de Linux antes de cada versión, y su cifrado propio, que es siempre solo una segunda capa sobre AES-256-GCM, tiene un reto abierto para quien quiera romperlo.

## Documentación

- [Guía](https://runcapsule.io/es/docs/guide/)
- [Instalación](https://runcapsule.io/es/docs/install/)
- [Escalado](https://runcapsule.io/es/docs/scaling/)
- [GPU](https://runcapsule.io/es/docs/gpu/)
- [Agentes](https://runcapsule.io/es/docs/agent/)
- [Versiones](https://runcapsule.io/docs/releases/) (English)
- [Comandos](https://runcapsule.io/es/docs/cli/)
- [Referencia de diseño](https://runcapsule.io/es/docs/design/)
- [El cifrado](https://runcapsule.io/es/docs/cipher/)
- [Versiones](https://runcapsule.io/versions/) (English)
- [Registro de cambios](https://runcapsule.io/changelog/) (English)
- [Política de seguridad](https://runcapsule.io/es/security/)
