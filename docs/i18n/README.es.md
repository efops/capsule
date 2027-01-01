<!-- Made by tools/site/i18n.py from tools/site/i18n/es/: change the text there. -->

# capsule

[English](../../README.md) · [Русский](README.ru.md) · [简体中文](README.zh.md) · [Türkçe](README.tr.md) · [Français](README.fr.md) · [Português](README.pt.md) · **Español** · [Deutsch](README.de.md) · [Italiano](README.it.md)

> Esto es una traducción. El texto que vale es el inglés. Todavía no la ha revisado una persona nativa. [Se agradecen las correcciones](https://github.com/efops/capsule/blob/main/tools/site/i18n/es/home.json). [La misma página en inglés](https://runcapsule.io/).

**Solo se ejecuta lo que usted aprobó. Cada ejecución queda registrada.**

capsule es un pequeño entorno de ejecución para Linux, sin demonio. Solo inicia un programa si está firmado por una clave en la que usted confía y cumple las reglas firmadas con él, y registra cada ejecución y cada rechazo.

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
- **Una factura pequeña.** Sin máquinas para un plano de control y con un sandbox cuyo coste, en núcleos propios, no se puede medir.
- **La seguridad que de otro modo añadirías después** está desde la primera ejecución: versiones firmadas, un sandbox, un registro.
- **Libre de usar y de cambiar.** El código fuente se puede leer y cada versión pasa a Apache 2.0 a los dos años.

Lo que no es: ni auditado por nadie independiente, ni veterano, ni obra de muchos. Es joven y lo ha escrito un solo autor, y más abajo se dice dónde encaja mejor otra cosa.

## Por qué capsule y no lo habitual

La mayoría de las formas de ejecutar software en Linux son de dos tipos: un motor que descarga y ejecuta imágenes, o un clúster con un plano de control. capsule no es ninguna de las dos.

[Siete preguntas, a las tres](https://runcapsule.io/es/compare/)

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

### ¿Necesita capsule root?

No. Las cápsulas se ejecutan en un espacio de nombres de usuario. Un pequeño ayudante añade lo que solo root puede hacer, como túneles rápidos, volúmenes con tamaño fijado y puertos por debajo de 1024, a los miembros de un grupo y hasta donde permita el operador. Eso vale también en hosts sin systemd, como Alpine: allí el ayudante también da su cgroup a la cápsula de un usuario.

### ¿Es capsule de código abierto?

Su código fuente está disponible bajo la Functional Source License: se puede usar, cambiar y ejecutar libremente, pero no revender como producto competidor. Cada versión pasa a Apache 2.0 dos años después de publicarse.

### ¿Se ha auditado capsule?

No. capsule es joven, lo ha escrito un solo autor y no ha pasado una auditoría de seguridad independiente. Sus pruebas se ejecutan en ocho distribuciones de Linux antes de cada versión, y su cifrado propio, que es siempre solo una segunda capa sobre AES-256-GCM, tiene un reto abierto para quien quiera romperlo.

[Las once preguntas](https://runcapsule.io/es/questions/)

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
