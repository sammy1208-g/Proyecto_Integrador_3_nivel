# Diccionario de variables

## rendimiento.csv
Una fila por petición medida por el servidor Go (paquete `internal/metricas`). 30 filas por operación.

| Variable | Tipo | Descripción |
|---|---|---|
| fecha_hora | Fecha y hora (ISO 8601) | Momento en que se registró la petición |
| operacion | Categórica | `enviar`, `bandeja`, `enviados` o `leer` |
| duracion_ms | Cuantitativa continua (ms) | Tiempo que tardó el servidor en responder |
| error | Texto | Vacío si la petición fue correcta; si no, el código del error |

## disponibilidad.csv
Una fila por revisión (una cada 10 s durante 60 minutos), hecha con `app-go/scripts/carga -modo disponibilidad`.

| Variable | Tipo | Descripción |
|---|---|---|
| fecha_hora | Fecha y hora (ISO 8601) | Momento de la revisión |
| resultado | Categórica | `OK` si el servidor respondió; otro valor si falló |
| duracion_ms | Cuantitativa continua (ms) | Latencia de la respuesta |
| detalle | Texto | Descripción del fallo; vacío si fue OK |

Los datos se midieron el 7 de diciembre de 2026 con el servidor en un solo equipo de la red local. No contienen contraseñas ni datos de usuarios.
