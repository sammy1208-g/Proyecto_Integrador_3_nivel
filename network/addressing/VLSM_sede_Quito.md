# Direccionamiento VLSM de la sede Quito

Bloque asignado por el curso: 10.10.0.0/16. El VLSM fue el mismo para todos los grupos.

| VLAN | Uso | Subred | Máscara | Puerta de enlace | Asignación |
|---|---|---|---|---|---|
| 10 | Usuarios | 10.10.0.0/26 | 255.255.255.192 | 10.10.0.1 | DHCP |
| 30 | Invitados | 10.10.0.64/27 | 255.255.255.224 | 10.10.0.65 | DHCP |
| 20 | Servidores | 10.10.0.96/28 | 255.255.255.240 | 10.10.0.97 | IP fija |
| 99 | Administración | 10.10.0.112/28 | 255.255.255.240 | 10.10.0.113 | IP fija |

Servidor de nuestra aplicación (diseño): SW-A1 Fa0/9, IP 10.10.0.99, puerto TCP 8080, FastAPI solo en 127.0.0.1:8443.
