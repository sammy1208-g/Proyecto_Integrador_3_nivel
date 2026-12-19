import os, pandas as pd
from docx import Document
from docx.shared import Pt, Cm, RGBColor
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.enum.table import WD_TABLE_ALIGNMENT
from docx.oxml.ns import qn
from docx.oxml import OxmlElement

AQUI = os.path.dirname(os.path.abspath(__file__))
T = lambda n: pd.read_csv(os.path.join(AQUI, "tablas", n))
def f(x, d=2):
    return f"{x:,.{d}f}".replace(",", "X").replace(".", ",").replace("X", ".")
doc = Document()
sec = doc.sections[0]
sec.page_width, sec.page_height = Cm(21.59), Cm(27.94)
sec.left_margin = sec.right_margin = sec.top_margin = sec.bottom_margin = Cm(2.54)
st = doc.styles["Normal"]; st.font.name = "Times New Roman"; st.font.size = Pt(11)
st.element.rPr.rFonts.set(qn("w:eastAsia"), "Times New Roman")
st.paragraph_format.space_after = Pt(6)
for nm, sz in (("Heading 1", 14), ("Heading 2", 12)):
    h = doc.styles[nm]; h.font.name = "Times New Roman"; h.font.size = Pt(sz); h.font.bold = True
    h.font.color.rgb = RGBColor(0, 0, 0); h.element.rPr.rFonts.set(qn("w:eastAsia"), "Times New Roman")
    h.paragraph_format.space_before = Pt(12); h.paragraph_format.space_after = Pt(6); h.paragraph_format.keep_with_next = True

def P(t, bold=False, italic=False, align=None, after=None):
    p = doc.add_paragraph(); r = p.add_run(t); r.bold = bold; r.italic = italic
    if align: p.alignment = align
    if after is not None: p.paragraph_format.space_after = Pt(after)
    return p
def B(t):
    p = doc.add_paragraph(style="List Bullet"); p.add_run(t); return p
def shade(cell, fill):
    tcPr = cell._tc.get_or_add_tcPr(); s = OxmlElement("w:shd")
    s.set(qn("w:val"), "clear"); s.set(qn("w:color"), "auto"); s.set(qn("w:fill"), fill); tcPr.append(s)
def cap(t):
    p = P(t, italic=True, after=10); p.paragraph_format.keep_with_next = False; return p
def table(rows, widths, header=True, size=9.5, num_from=1):
    tb = doc.add_table(rows=len(rows), cols=len(rows[0])); tb.style = "Table Grid"; tb.alignment = WD_TABLE_ALIGNMENT.CENTER
    tb.autofit = False
    tblPr = tb._tbl.tblPr; lay = OxmlElement("w:tblLayout"); lay.set(qn("w:type"), "fixed"); tblPr.append(lay)
    for j, w in enumerate(widths): tb.columns[j].width = Cm(w)
    for i, row in enumerate(rows):
        tr = tb.rows[i]
        trPr = tr._tr.get_or_add_trPr(); cs = OxmlElement("w:cantSplit"); trPr.append(cs)
        if i == 0 and header:
            th = OxmlElement("w:tblHeader"); trPr.append(th)
        for j, v in enumerate(row):
            c = tr.cells[j]; c.width = Cm(widths[j]); c.text = ""
            p = c.paragraphs[0]; p.paragraph_format.space_after = Pt(0); p.paragraph_format.keep_with_next = (i < len(rows) - 1)
            r = p.add_run(str(v)); r.font.size = Pt(size)
            if i == 0 and header:
                r.bold = True; shade(c, "D9E2F3")
            if j >= num_from and i > 0 and str(v).replace(",", "").replace(".", "").replace("%", "").replace("-", "").replace("±", "").strip().isdigit():
                p.alignment = WD_ALIGN_PARAGRAPH.RIGHT
    return tb
def fig(name, w=15.5):
    doc.add_picture(os.path.join(AQUI, "figuras", name), width=Cm(w))
    doc.paragraphs[-1].alignment = WD_ALIGN_PARAGRAPH.CENTER
    doc.paragraphs[-1].paragraph_format.keep_with_next = True

# footer con número de página
fp = sec.footer.paragraphs[0]; fp.alignment = WD_ALIGN_PARAGRAPH.CENTER
for t, v in (("begin", None), (None, "PAGE"), ("end", None)):
    r = fp.add_run()
    if t:
        e = OxmlElement("w:fldChar"); e.set(qn("w:fldCharType"), t); r._r.append(e)
    else:
        e = OxmlElement("w:instrText"); e.set(qn("xml:space"), "preserve"); e.text = v; r._r.append(e)

rr = T("resumen_rendimiento.csv").set_index("operacion")
fr = T("frecuencias_enviar.csv")
rl = T("resumen_latencia_disponibilidad.csv").iloc[0]
dp = T("disponibilidad.csv").set_index("Unnamed: 0")["valor"]
fd = T("frecuencias_disponibilidad.csv")
NOM = {"enviar": "Enviar mensaje", "bandeja": "Bandeja de entrada", "enviados": "Enviados", "leer": "Leer mensaje"}

# portada / título
P("Proyecto Integrador: Sistema de Gestión de Correos Internos", bold=True, align=WD_ALIGN_PARAGRAPH.CENTER, after=2).runs[0].font.size = Pt(14)
P("Informe estadístico: rendimiento, disponibilidad y usabilidad", bold=True, align=WD_ALIGN_PARAGRAPH.CENTER, after=2)
P("Samantha Chamorro · Jeniffer Condor · Luis Quisnancela", align=WD_ALIGN_PARAGRAPH.CENTER, after=2)
P("Universidad Internacional del Ecuador · Ingeniería en Sistemas de la Información · Diciembre de 2026", align=WD_ALIGN_PARAGRAPH.CENTER, after=12)

doc.add_heading("1. Resumen", 1)
P(f"Este informe analiza las mediciones reales del sistema de correos internos: el tiempo de respuesta de las cuatro operaciones principales (30 repeticiones cada una), una prueba de disponibilidad de 60 minutos y las pruebas de usabilidad con personas. El resultado es que el sistema cumple los cuatro requisitos medibles. Todas las operaciones respondieron en menos de {f(rr.maximo.max(),1)} ms frente a un umbral de 2000 ms (RNF-01). La disponibilidad fue del 100 % en {int(dp['peticiones'])} revisiones, frente a un mínimo de 95 % (RNF-02). En usabilidad, 4 de 5 personas enviaron un mensaje sin ayuda en 3 minutos o menos con el cliente de consola, que es justo el umbral del 80 % (RNF-05). Las mediciones no pasaron por el enlace entre las dos sedes, y eso se explica en la sección 7.")

doc.add_heading("2. Requisitos que se evalúan", 1)
table([["Requisito", "Criterio de aceptación", "Dato que lo evalúa"],
       ["RNF-01 Rendimiento", "Al menos 95 % de las peticiones responde en máximo 2 s (30 repeticiones por operación)", "rendimiento.csv"],
       ["RNF-02 Disponibilidad", "Respuesta en al menos 95 % del tiempo durante una prueba continua de 1 hora", "disponibilidad.csv"],
       ["RNF-05 Usabilidad", "Al menos 4 de 5 personas envían un mensaje sin ayuda en máximo 3 minutos", "Prueba con usuarios (CP-32)"],
       ["RNF-07 Validación científica", "Pruebas repetibles; conclusiones sustentadas en datos", "Todo el informe; script y datos en el repositorio"]],
      [3.8, 8.2, 4.5], num_from=9)
cap("Tabla 1. Requisitos evaluados y de dónde sale el dato.")

doc.add_heading("3. Datos y método", 1)
P("Las mediciones salen de dos programas del repositorio. El servidor Go guarda el tiempo de cada petición en un archivo CSV (paquete internal/metricas), y el programa app-go/scripts/carga repite las pruebas. Todo se midió el 7 de diciembre de 2026 con el servidor en un solo equipo de la red local, sin pasar por el enlace entre las dos sedes. Según el informe de la Fase 4 de POO, el rendimiento se midió desde el mismo equipo del servidor.")
B("Rendimiento: 4 operaciones (enviar, bandeja de entrada, enviados y leer) × 30 repeticiones = 120 mediciones. Variable: tiempo de respuesta en ms (cuantitativa continua).")
B(f"Disponibilidad: una petición cada 10 segundos durante 60 minutos = {int(dp['peticiones'])} revisiones. Variables: resultado (OK o fallo) y latencia en ms.")
B("Usabilidad: 5 personas con el cliente de consola (CP-32) y 3 personas con la interfaz web. Variables: si completó la tarea sin ayuda y el tiempo.")
P("Depuración. Revisamos los archivos antes de analizarlos: no hay valores vacíos, ni tiempos menores o iguales a cero, ni errores registrados (0 de 120 en rendimiento; 0 de 361 en disponibilidad). Los valores atípicos se marcaron con la regla de 1,5 veces el rango intercuartil y no se eliminaron, porque son mediciones reales; solo se informan.")
P("Técnicas. Usamos estadística descriptiva (media, mediana, desviación estándar muestral, coeficiente de variación, rango y percentil 95), tablas de frecuencia, intervalos de confianza del 95 % para la media (distribución t) y la prueba de Shapiro-Wilk para revisar si los tiempos siguen una distribución normal. No hicimos contrastes entre grupos porque, con las mediciones en un solo equipo, no hay dos grupos que comparar; eso queda para la medición entre sedes.")

doc.add_heading("4. Resultados de rendimiento (RNF-01)", 1)
rows = [["Operación", "n", "Media (ms)", "Mediana (ms)", "Desv. est. (ms)", "CV (%)", "Mín–Máx (ms)", "P95 (ms)", "IC 95 % de la media (ms)"]]
for op in ["enviar", "bandeja", "enviados", "leer"]:
    x = rr.loc[op]
    rows.append([NOM[op], int(x.n), f(x.media), f(x.mediana), f(x.desv), f(x.cv, 1), f"{f(x.minimo,1)}–{f(x.maximo,1)}", f(x.p95), f"{f(x.ic_inf)}–{f(x.ic_sup)}"])
table(rows, [2.7, 0.8, 1.5, 1.7, 1.7, 1.2, 2.2, 1.4, 2.4], size=8.5)
cap("Tabla 2. Medidas descriptivas del tiempo de respuesta por operación (30 repeticiones cada una).")
fig("fig1_boxplot_operaciones.png")
cap("Figura 1. Diagrama de cajas de los tiempos por operación. El rombo rojo es la media.")
P(f"Enviar un mensaje es la operación más lenta (media de {f(rr.loc['enviar'].media,1)} ms) porque guarda datos en la base. Las otras tres tardan unos 9 ms. En todas, el percentil 95 está muy por debajo del umbral: el mayor es {f(rr.p95.max(),1)} ms, que es el {f(100*rr.p95.max()/2000,1)} % de los 2000 ms permitidos. El 100 % de las 120 peticiones respondió dentro del umbral, así que RNF-01 se cumple con mucho margen.")
P(f"La variación es baja en tres operaciones (CV entre {f(rr.loc[['enviar','bandeja','enviados']].cv.min(),1)} % y {f(rr.loc[['enviar','bandeja','enviados']].cv.max(),1)} %). Leer mensaje varía más (CV de {f(rr.loc['leer'].cv,1)} %) por un valor atípico de {f(rr.loc['leer'].maximo,1)} ms. La prueba de Shapiro-Wilk indica que solo los tiempos de enviar son compatibles con una distribución normal (p = 0,19); en las demás operaciones los datos tienen cola a la derecha, así que usamos la mediana y el percentil 95 como medidas principales, y los intervalos de confianza de esas tres son aproximados.")
rows = [["Clase (ms)", "Marca", "f", "F", "fr", "Fr", "%"]]
for _, x in fr.iterrows():
    rows.append([x.clase.replace("-", "–"), f(x.marca, 1), int(x.f), int(x.F), f(x.fr, 3), f(x.Fr, 3), f(x["%"], 1)])
rows.append(["Total", "", 30, "", "1,000", "", "100,0"])
table(rows, [3.0, 1.8, 1.4, 1.4, 1.8, 1.8, 1.8], size=9)
cap("Tabla 3. Distribución de frecuencias del tiempo al enviar un mensaje (n = 30, ancho de clase 5 ms).")
fig("fig2_histograma_enviar.png", 14)
cap("Figura 2. Histograma del tiempo al enviar un mensaje.")
P(f"El 43,3 % de los envíos tardó entre 35 y 40 ms, y el 86,7 % tardó menos de 45 ms. Solo 2 de 30 envíos pasaron de 50 ms.")

doc.add_heading("5. Resultados de disponibilidad (RNF-02)", 1)
rows = [["Medida", "Resultado"],
        ["Duración de la prueba", f"{f(dp['minutos'],0)} minutos"],
        ["Revisiones (una cada 10 s)", f"{int(dp['peticiones'])}"],
        ["Revisiones correctas / fallidas", f"{int(dp['ok'])} / {int(dp['fallidas'])}"],
        ["Disponibilidad medida", f"{f(dp['disponibilidad_pct'],1)} %"],
        ["Cota inferior al 95 % de confianza", f"{f(dp['cota_inf_95_pct'],1)} %"],
        ["Latencia media ± desviación estándar", f"{f(rl.media)} ± {f(rl.desv)} ms"],
        ["Mediana / P95 / máximo", f"{f(rl.mediana,1)} / {f(rl.p95,1)} / {f(rl.maximo,1)} ms"],
        ["IC 95 % de la latencia media", f"{f(rl.ic_inf)}–{f(rl.ic_sup)} ms"]]
table(rows, [8.0, 6.0], size=10, num_from=9)
cap("Tabla 4. Resultados de la prueba de disponibilidad de 60 minutos.")
fig("fig3_disponibilidad_60min.png")
cap("Figura 3. Latencia de cada revisión durante la prueba. La línea roja es la media.")
P(f"El servidor respondió las {int(dp['peticiones'])} revisiones, sin una sola interrupción. La disponibilidad medida es del 100 %. Como no hubo fallos, la cota inferior se calcula con la regla del complemento (0,05^(1/{int(dp['peticiones'])})): con 95 % de confianza, la disponibilidad real es de al menos {f(dp['cota_inf_95_pct'],1)} %, por encima del 95 % exigido. La latencia fue estable (CV de {f(rl.cv,1)} %), con picos aislados de hasta {f(rl.maximo,1)} ms. RNF-02 se cumple.")

doc.add_heading("6. Resultados de usabilidad (RNF-05)", 1)
table([["Prueba", "Participantes", "Resultado", "Tiempos"],
       ["Cliente de consola (CP-32)", "5", "4 de 5 (80 %) enviaron un mensaje sin ayuda en máximo 3 minutos", "Entre 2 y 3 minutos (tomados a mano, aproximados); 1 persona necesitó ayuda y tardó entre 4 y 5"],
       ["Interfaz web", "3", "3 de 3 (100 %) enviaron un mensaje sin ayuda en máximo 3 minutos; 22 de 24 tareas sin ayuda (92 %)", "Enviar un mensaje: 1:05, 0:41 y 0:27 (media de 44 s); dificultad media de 1,4 sobre 5"]],
      [3.4, 2.3, 5.4, 5.4], size=9, num_from=9)
cap("Tabla 5. Pruebas de usabilidad con personas.")
P("Con la consola, el resultado (4 de 5) es justo el mínimo que pide RNF-05, así que se cumple sin margen. Con la interfaz web las 3 personas lo lograron, pero con solo 3 el margen es pequeño: si una hubiera fallado, el resultado habría sido 67 %. Lo que más costó fue iniciar sesión: 2 de las 3 personas necesitaron ayuda por las mayúsculas y por la arroba del correo, y con ese hallazgo se agregaron la casilla «Mostrar contraseña» y los textos de ayuda. No se repitió la prueba después del cambio.")

doc.add_heading("7. Cumplimiento y limitaciones", 1)
table([["Requisito", "Umbral", "Resultado", "¿Cumple?"],
       ["RNF-01 Rendimiento", "P95 ≤ 2000 ms", f"P95 máximo de {f(rr.p95.max(),1)} ms; 100 % dentro del umbral", "Sí"],
       ["RNF-02 Disponibilidad", "≥ 95 % en 1 hora", f"100 % ({int(dp['peticiones'])} de {int(dp['peticiones'])})", "Sí"],
       ["RNF-05 Usabilidad", "≥ 4 de 5 sin ayuda en 3 min", "4 de 5 con consola; 3 de 3 con la web", "Sí, sin margen"],
       ["RNF-07 Validación científica", "Pruebas repetibles", "Datos, script y tablas en el repositorio", "Sí"]],
      [4.0, 3.6, 5.6, 2.8], size=9.5, num_from=9)
cap("Tabla 6. Cumplimiento de los requisitos medibles.")
P("Limitaciones:", bold=True, after=2)
B("Las mediciones de rendimiento y disponibilidad se hicieron con el servidor en un solo equipo de la red local. Miden el sistema, no la red entre las dos sedes, así que no incluyen la latencia del enlace ni de OSPF.")
B("La prueba de disponibilidad duró una hora. No dice nada sobre períodos más largos.")
B("Los datos de usabilidad son pocos (5 y 3 personas, conocidas del equipo) y los tiempos de la consola se tomaron a mano.")
B("Solo los tiempos de enviar son compatibles con una distribución normal; en las demás operaciones los intervalos de confianza son aproximados.")
B("Los percentiles 95 de este informe vienen del archivo rendimiento.csv del repositorio. El informe de la Fase 4 de POO cita 51,7 ms para enviar porque salió de otra ejecución; ambos valores están muy por debajo del umbral.")
P("Siguiente paso. Cuando la red entre sedes esté funcionando, repetimos las mismas pruebas con el programa scripts/carga desde un equipo de la otra sede. Con esos datos se puede comparar con esta medición (prueba t de Welch entre «mismo equipo» y «entre sedes») y medir cuánto aporta la red a los tiempos.")

doc.add_heading("Anexo A. Diccionario de variables", 1)
table([["Archivo", "Variable", "Tipo", "Descripción"],
       ["rendimiento.csv", "fecha_hora", "Fecha y hora (ISO 8601)", "Momento en que se registró la petición"],
       ["rendimiento.csv", "operacion", "Categórica", "enviar, bandeja, enviados o leer"],
       ["rendimiento.csv", "duracion_ms", "Cuantitativa continua (ms)", "Tiempo que tardó el servidor en responder"],
       ["rendimiento.csv", "error", "Texto", "Vacío si la petición fue correcta; si no, el código del error"],
       ["disponibilidad.csv", "fecha_hora", "Fecha y hora (ISO 8601)", "Momento de la revisión (una cada 10 s)"],
       ["disponibilidad.csv", "resultado", "Categórica", "OK si el servidor respondió; fallo en caso contrario"],
       ["disponibilidad.csv", "duracion_ms", "Cuantitativa continua (ms)", "Latencia de la respuesta"],
       ["disponibilidad.csv", "detalle", "Texto", "Descripción del fallo; vacío si fue OK"]],
      [3.4, 2.8, 4.2, 5.8], size=9, num_from=9)
cap("Tabla 7. Variables de los archivos de datos.")
doc.add_heading("Anexo B. Archivos del análisis", 1)
B("research/data/: rendimiento.csv, disponibilidad.csv y el diccionario de variables.")
B("research/analysis/analisis_estadistico.py: calcula todas las tablas y figuras de este informe.")
B("research/analysis/tablas/ y figuras/: salidas del script.")
P("Para repetir el análisis, desde research/analysis: python analisis_estadistico.py (requiere pandas, numpy, scipy y matplotlib).")
P("Uso de IA: utilizamos Claude (Anthropic) para organizar este informe y preparar el script de análisis. El equipo revisó los datos, los resultados y las interpretaciones.", italic=True)
doc.save(os.path.join(AQUI, "Informe_Estadistico_Grupo6.docx"))
print("ok")
