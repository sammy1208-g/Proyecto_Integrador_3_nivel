# Proyecto Integrador: Plataforma Empresarial Distribuida

Plataforma empresarial distribuida para una empresa de soluciones tecnológicas con dos sedes. Este repositorio contiene el componente de aplicación: un sistema de gestión de correos internos con arquitectura cliente-servidor en Go, que se integra con un servicio de autenticación en FastAPI.

## Estado del proyecto

### Interfaz gráfica y correcciones de la Fase 4
Interfaz gráfica web en Go (`app-go/internal/gui`, se abre desde `app-go/cmd/gui`) sobre la misma aplicación, más las correcciones que se sugirieron en la Fase 4.

- [Documento Interfaz gráfica - POO](docs/Interfaz_POO_Grupo6.pdf)

Cómo instalarla y ejecutarla: sección "5. Interfaz gráfica" más abajo.

### Fase 4: Programación de la Aplicación
Aplicación cliente-servidor en Go (carpeta `app-go`), integrada con FastAPI por HTTPS.

- [Documento Fase 4 - POO](docs/Fase4_POO_Grupo6.pdf)
- [Diagrama de clases actualizado (Fase 4)](docs/Diagrama_UML_actualizado_Fase4.drawio.png)
- [Arquitectura cliente-servidor actualizada](docs/Arquitectura_cliente-servidor_ACTUALIZADO.drawio.png)
- [Diagrama de secuencia de autenticación actualizado](docs/Diagrama_secuencia_de_autenticacion_ACTUALIZADO.drawio.png)

El resto de este README explica cómo instalar y ejecutar la aplicación.

### Fase 3: Diseño
Documento del diseño preliminar del sistema de gestión de correos internos:

- [Documento Fase 3 - POO](docs/Fase3_POO_Grupo6.pdf)

### Fase 2: Análisis y requisitos
Documento de análisis y requisitos de la aplicación de gestión de correos internos:

- [Documento Fase 2 - POO](docs/Fase2_POO_Grupo6.pdf)

El documento incluye el objetivo de la aplicación, los actores, el alcance, la tabla de requisitos, el diagrama de casos de uso con sus fichas, la matriz de trazabilidad, los cambios respecto a la Fase 1 y la declaración de uso de IA.

Diagramas:

- [Diagrama de casos de uso](docs/Diagrama_de_casos_de_uso.jpeg)
- [Diagrama de clases actualizado](docs/Diagrama_Clases_Fase2.drawio.png)

### Fase 1: Contexto, planificación y organización
Documento de contextualización, planificación y organización de la gestión de correos internos:

- [Documento de la Fase 1 - POO](docs/Proyecto_Integrador_POO_Fase_1.pdf)

Diagrama:

- [Diagrama UML INICIAL](docs/DIAGRAMA_UML_INICIAL.jpeg)

Video fase 1:

- https://youtu.be/SZ02d5b7oJc

## Sistema seleccionado
Gestión de correos internos: mensajería entre usuarios registrados, con bandeja de entrada, enviados, lectura y eliminación de mensajes, e inicio de sesión con el servicio FastAPI. El administrador registra y desactiva usuarios.

## Descripción y arquitectura

```
Cliente de consola (Go) --HTTPS/JSON--> Servidor Go --HTTPS/JSON--> FastAPI (autenticación)
                                            |
                                         SQLite (mensajes)
```

- **Cliente** (`app-go/cmd/cliente`): menús en consola. Guarda el token de sesión solo en memoria.
- **Servidor** (`app-go/cmd/servidor`): valida los datos, ejecuta las operaciones de correo y guarda los mensajes en SQLite.
- **FastAPI** (`auth-service`): inicia sesión y emite el token (JWT). La aplicación Go no guarda contraseñas: solo las reenvía a FastAPI por HTTPS.
- Cada operación protegida del servidor valida el token con FastAPI. Sin token, vencido, cerrado o de un usuario desactivado, responde 401.
- Al cerrar sesión, el servidor guarda en SQLite la huella (SHA-256) del token, nunca el token. Así la sesión cerrada sigue rechazada aunque se reinicie el servidor. Las huellas se borran cuando el token ya habría vencido (20 minutos).
- **Interfaz gráfica** (`app-go/cmd/gui`): programa en Go que sirve páginas web en el navegador. Solo pide y muestra datos: usa el mismo `ClienteCorreo` que el cliente de consola, así que las operaciones pasan por el servidor Go y la sesión por FastAPI.

## Requisitos

- Go 1.26 o superior (lo pide el driver de SQLite; si tiene una versión menor, Go la descarga sola y necesita internet la primera vez).
- Python 3.11 o superior (solo para el servicio FastAPI).
- Dos equipos en la misma red para la prueba de ejecución distribuida (sirve también un solo equipo con 127.0.0.1).

## Instalación y ejecución

Los comandos son para Windows (PowerShell). Se ejecutan en el orden indicado, cada programa en su propia ventana.

### 1. Certificado HTTPS de pruebas (una sola vez, en el equipo del servidor)

```powershell
cd app-go
go run ./scripts/gencert -ips 127.0.0.1,IP_DEL_SERVIDOR -out certs
```

Copiamos `certs\cert.pem` (solo el certificado, nunca `key.pem`) al equipo del cliente, dentro de su carpeta `app-go\certs`. Esa carpeta no viene en el repositorio (está en `.gitignore`), así que en el equipo del cliente primero se crea:

```powershell
cd app-go
New-Item -ItemType Directory -Force certs
```

El certificado se generó con las direcciones IP del servidor (`-ips`); si el servidor cambia de IP, hay que generarlo otra vez.

### 2. Servicio FastAPI

```powershell
cd auth-service
python -m venv .venv
.\.venv\Scripts\python.exe -m pip install -r requirements.txt
$env:AUTH_SECRET = "una-frase-secreta-de-mas-de-32-caracteres"
.\.venv\Scripts\python.exe crear_admin.py
.\.venv\Scripts\python.exe -m uvicorn app.main:app --host 0.0.0.0 --port 8443 --ssl-keyfile ..\app-go\certs\key.pem --ssl-certfile ..\app-go\certs\cert.pem
```

`crear_admin.py` crea el administrador; la contraseña se escribe por teclado y no queda en el código.

### 3. Servidor Go

```powershell
cd app-go
go build ./...
$env:SERVIDOR_DIR  = "0.0.0.0:8080"
$env:AUTH_URL      = "https://IP_DE_FASTAPI:8443"
$env:AUTH_CA_CERT  = "certs\cert.pem"
$env:SERVIDOR_CERT = "certs\cert.pem"
$env:SERVIDOR_KEY  = "certs\key.pem"
go run ./cmd/servidor
```

### 4. Cliente Go

```powershell
cd app-go
$env:SERVIDOR_URL     = "https://IP_DEL_SERVIDOR:8080"
$env:SERVIDOR_CA_CERT = "certs\cert.pem"
go run ./cmd/cliente
```

Menú del cliente: 1 Bandeja, 2 Nuevo mensaje, 3 Enviados, 4 Leer, 5 Eliminar, 6 Cerrar sesión. Para el administrador también: 7 Registrar usuario, 8 Desactivar usuario. La contraseña no se muestra al escribirla.

### 5. Interfaz gráfica

Se usa con el servidor Go y FastAPI ya encendidos (pasos 1 a 3). No necesita instalar nada más: usa solo la biblioteca estándar de Go y se ve en cualquier navegador.

```powershell
cd app-go
$env:SERVIDOR_URL     = "https://IP_DEL_SERVIDOR:8080"
$env:SERVIDOR_CA_CERT = "certs\cert.pem"
$env:GUI_DIRECCION    = "127.0.0.1:9090"
go run ./cmd/gui
```

El programa muestra `Interfaz lista. Abra en el navegador: http://127.0.0.1:9090`. Se abre esa dirección en el navegador del mismo equipo.

**Interfaz en un equipo y servidores en otro.** En el equipo de la interfaz (con su `certs\cert.pem` copiado, como en el paso 1) se pone `SERVIDOR_URL` con la IP del equipo del servidor y la interfaz se deja escuchar en toda la red:

```powershell
$env:GUI_DIRECCION = "0.0.0.0:9090"
go run ./cmd/gui
```

El navegador se abre en `http://IP_DEL_EQUIPO_DE_LA_INTERFAZ:9090` (con `ipconfig` se ve la IP). La primera vez, Windows pregunta si permite el acceso a la red: se acepta para redes privadas. En el equipo del servidor, el puerto 8080 también debe estar permitido en el firewall.

- Pantallas: inicio de sesión, bandeja de entrada, enviados, nuevo mensaje, leer mensaje, eliminar (con confirmación) y cerrar sesión. El administrador también ve registrar usuario y desactivar usuario.
- Si falta `SERVIDOR_URL` o `GUI_DIRECCION`, el programa lo dice y no arranca.
- Con `GUI_DIRECCION=127.0.0.1:9090` la interfaz solo se abre desde el mismo equipo. Entre el navegador y la interfaz se usa HTTP (por eso el navegador dice "No es seguro"); el tramo hacia el servidor Go sigue siendo HTTPS.
- En las pantallas con contraseña hay una casilla "Mostrar contraseña" para revisar lo escrito; la contraseña está oculta mientras no se marque.
- Se puede usar solo con el teclado (Tab y Enter). Cada campo tiene su etiqueta.

## Variables de entorno

Las direcciones no están en el código. En `app-go/.env.example` hay un ejemplo con todos los valores. Go no lee ese archivo por sí solo: los valores se ponen en la ventana con `$env:NOMBRE = "valor"`.

| Variable | Programa | Para qué sirve |
|---|---|---|
| `SERVIDOR_DIR` | servidor | Dirección donde escucha (por defecto `:8080`) |
| `AUTH_URL` | servidor | Dirección de FastAPI (obligatoria) |
| `AUTH_CA_CERT` | servidor | Certificado en que confía para hablar con FastAPI |
| `SERVIDOR_CERT`, `SERVIDOR_KEY` | servidor | Certificado y llave HTTPS (sin ellos usa HTTP y avisa) |
| `DB_PATH` | servidor | Archivo SQLite (por defecto `correo.db`) |
| `METRICAS_CSV` | servidor | Archivo de tiempos por operación (por defecto `metricas.csv`) |
| `SERVIDOR_URL` | cliente y gui | Dirección del servidor Go (obligatoria) |
| `SERVIDOR_CA_CERT` | cliente y gui | Certificado del servidor |
| `GUI_DIRECCION` | gui | Dirección donde se abre la interfaz, por ejemplo `127.0.0.1:9090` (obligatoria) |
| `AUTH_SECRET` | FastAPI | Secreto del token, mínimo 32 caracteres |

## Usuarios de prueba (ficticios)

El administrador se crea con `crear_admin.py`. Los demás los registra el administrador desde la opción 7 del cliente.

| Nombre | Correo | Rol |
|---|---|---|
| Admin Prueba | admin@empresa.test | administrador |
| Luis Prueba | luis@empresa.test | usuario |
| Jeniffer Prueba | jeni@empresa.test | usuario |

Las contraseñas de prueba las define cada quien al crearlos (por ejemplo `ClavePrueba123`, inventada para pruebas); ninguna contraseña real se sube al repositorio.

## Estructura de carpetas

```
app-go/
  cmd/servidor/            arranca el servidor
  cmd/cliente/             arranca el cliente de consola
  cmd/gui/                 arranca la interfaz gráfica web
  internal/modelo/         Usuario, Mensaje, Sesion y errores comunes
  internal/autenticacion/  ClienteAutenticacion (habla con FastAPI) y la interfaz ValidadorSesion
  internal/repositorio/    RepositorioBD (SQLite), RepositorioMemoria (pruebas) y la interfaz RepositorioMensajes
  internal/servidor/       ServidorCorreo, la interfaz ServicioCorreo, las rutas HTTP y ValidarSesion
  internal/cliente/        ClienteCorreo (peticiones, token, tiempo de espera de 10 s)
  internal/metricas/       MedidorTiempos y RegistroTiempo (exporta CSV)
  internal/gui/            interfaz gráfica web: pantallas (plantillas HTML) y rutas; reutiliza ClienteCorreo
  scripts/gencert/         genera el certificado HTTPS de pruebas
  scripts/carga/           pruebas de rendimiento, usuarios y disponibilidad (CP-27, CP-28, CP-33)
auth-service/              servicio de autenticación (FastAPI)
network/                   configuración e información de red
research/                  instrumentos, datos y análisis estadístico
docs/                      documentos y diagramas del proyecto
```

## Cómo ejecutar las pruebas

```powershell
cd app-go
go test ./... -v
```

Las pruebas automáticas cubren los casos CP-01 a CP-24, CP-26, CP-27, CP-29, CP-30, CP-31 y CP-34 del plan de la Fase 3, más las pruebas de la interfaz gráfica (`internal/gui`: inicio de sesión, contraseña oculta, etiquetas de cada campo, sesión vencida, servidor sin respuesta, operaciones sin sesión) y las del cierre de sesión guardado en SQLite (`internal/autenticacion` y `TestSesionesCerradasSobreviven`). `TestCP31_EstructuraModular` ahora pide 7 paquetes en `internal/` y 3 programas en `cmd/` (se agregaron `gui` y `cmd/gui`). Cada prueba lleva el código en su nombre (por ejemplo `TestCP13_LeerAjenoOInexistente`). Usan un FastAPI simulado y un repositorio en memoria, así que cada componente se prueba por separado. `TestRepositorioSQLite` prueba SQLite real.

Las pruebas con equipos reales se hacen con el programa de `scripts/carga` (servidor y FastAPI encendidos):

```powershell
$env:SERVIDOR_URL = "https://IP_DEL_SERVIDOR:8080"; $env:SERVIDOR_CA_CERT = "certs\cert.pem"
$env:CARGA_ADMIN  = "admin@empresa.test";           $env:CARGA_CLAVE = "clave del administrador de prueba"
go run ./scripts/carga -modo rendimiento      # CP-27 y CP-34: 30 repeticiones por operación
go run ./scripts/carga -modo usuarios         # CP-33: 20 usuarios y 10 conectados a la vez
go run ./scripts/carga -modo disponibilidad -minutos 60 -cada 10   # CP-28: una hora
```

CP-25 (cliente en otro equipo) y CP-32 (usuarios sin ayuda) se hacen a mano; sus resultados están en el PDF de la Fase 4.

## Licencia
Este proyecto usa la licencia MIT. Ver el archivo `LICENSE`.

## Créditos y uso de IA

**Librerías:** biblioteca estándar de Go; `modernc.org/sqlite` (driver SQLite escrito en Go, licencia BSD-3) y `golang.org/x/term` (oculta la contraseña en el cliente de consola; la mantiene el equipo de Go, licencia BSD-3). La interfaz gráfica usa solo `html/template`, `embed` y `net/http` de la biblioteca estándar, sin librerías nuevas. En `auth-service`: FastAPI, Uvicorn, argon2-cffi y PyJWT.

**Código ajeno:** no se copió código de otros proyectos.

**Uso de IA:** utilizamos Claude (Anthropic) como apoyo para que sea una guía sobre organización del proyecto, revisar la redacción, ordenar el documento y explicar ciertos conceptos ambiguos; y en la Fase 4 y en la interfaz gráfica para preparar borradores de código en Go y de las pruebas. El equipo revisó, ejecutó y corrigió el código y las decisiones de diseño, y asume la responsabilidad del resultado.

## Autores

- Samantha Chamorro: Coordinación y Documentación (APOYO: Jeniffer Condor)
- Luis Quisnancela: Infraestructura y seguridad (APOYO: Samantha Chamorro)
- Jeniffer Condor: Desarrollo de la aplicación (APOYO: Luis Quisnancela)

### Qué hizo cada una en la Fase 4

- **Samantha Chamorro:** servidor (`internal/servidor`), modelo, `ClienteAutenticacion` con HTTPS, endpoints nuevos en FastAPI, scripts de carga, pruebas y documento de la fase.
- **Jeniffer Condor:** cliente de consola (`cmd/cliente`, `internal/cliente`) y prueba en dos equipos.
- **Luis Quisnancela:** repositorio SQLite, medidor de tiempos, programa servidor (`cmd/servidor`) y generador de certificado.
