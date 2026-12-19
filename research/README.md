# research/

- `data/`: datos medidos (`rendimiento.csv`, `disponibilidad.csv`) y `diccionario_variables.md`.
- `analysis/`: `analisis_estadistico.py` (calcula las tablas y las figuras), `crear_informe.py` (arma el informe), `Informe_Estadistico_Grupo6.docx`, y las carpetas `tablas/` y `figuras/` con las salidas.
- `instruments/`: instrumentos de medición (los programas de medición están en `app-go/scripts/carga` y `app-go/internal/metricas`).

Para repetir el análisis, desde `research/analysis`: `python analisis_estadistico.py` y luego `python crear_informe.py` (requiere pandas, numpy, scipy, matplotlib y python-docx).
