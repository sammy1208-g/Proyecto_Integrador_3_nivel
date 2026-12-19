"""Análisis estadístico del Proyecto Integrador (Grupo 6, Tecnología y Sociedad / Estadística).

Lee research/data/rendimiento.csv y research/data/disponibilidad.csv, calcula las medidas
descriptivas, las tablas de frecuencia y los intervalos de confianza, y guarda tablas (CSV)
y figuras (PNG) en research/analysis/. Se ejecuta desde la carpeta research/analysis:

    python analisis_estadistico.py
"""
import os, math
import numpy as np, pandas as pd
import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt
from scipy import stats

AQUI = os.path.dirname(os.path.abspath(__file__))
DATOS = os.path.join(AQUI, "..", "data")
FIG = os.path.join(AQUI, "figuras")
TAB = os.path.join(AQUI, "tablas")
UMBRAL_MS = 2000      # RNF-01: 95 % de las peticiones en máximo 2 s
UMBRAL_DISP = 95.0    # RNF-02: respuesta en al menos 95 % del tiempo
OPS = ["enviar", "bandeja", "enviados", "leer"]
NOMBRES = {"enviar": "Enviar mensaje", "bandeja": "Bandeja de entrada", "enviados": "Enviados", "leer": "Leer mensaje"}

def resumen(x):
    x = np.asarray(x, float); n = len(x)
    m, s = x.mean(), x.std(ddof=1)
    ic = stats.t.interval(0.95, n - 1, loc=m, scale=s / math.sqrt(n))
    q1, q3 = np.percentile(x, [25, 75])
    atip = int(((x < q1 - 1.5 * (q3 - q1)) | (x > q3 + 1.5 * (q3 - q1))).sum())
    return dict(n=n, media=m, mediana=float(np.median(x)), desv=s, cv=100 * s / m, minimo=x.min(),
                maximo=x.max(), rango=x.max() - x.min(), p95=float(np.percentile(x, 95)),
                ic_inf=ic[0], ic_sup=ic[1], atipicos=atip, pct_en_umbral=100 * (x <= UMBRAL_MS).mean())

def frecuencias(x, ancho, inicio):
    x = np.asarray(x, float)
    fin = inicio + ancho * math.ceil((x.max() - inicio + 1e-9) / ancho)
    bordes = np.arange(inicio, fin + ancho, ancho)
    f, _ = np.histogram(x, bins=bordes)
    t = pd.DataFrame({"clase": [f"[{a:g}-{b:g})" for a, b in zip(bordes[:-1], bordes[1:])],
                      "marca": (bordes[:-1] + bordes[1:]) / 2, "f": f})
    t["F"] = t.f.cumsum(); t["fr"] = (t.f / t.f.sum()).round(3); t["Fr"] = (t.F / t.f.sum()).round(3)
    t["%"] = (100 * t.fr).round(1)
    return t

def main():
    r = pd.read_csv(os.path.join(DATOS, "rendimiento.csv"))
    d = pd.read_csv(os.path.join(DATOS, "disponibilidad.csv"))
    # depuración: vacíos, errores y duplicados
    dep = {"filas_rendimiento": len(r), "filas_disponibilidad": len(d),
           "duraciones_vacias": int(r.duracion_ms.isna().sum() + d.duracion_ms.isna().sum()),
           "errores_rendimiento": int(r.error.notna().sum()), "fallos_disponibilidad": int((d.resultado != "OK").sum()),
           "duraciones_no_positivas": int((r.duracion_ms <= 0).sum() + (d.duracion_ms <= 0).sum())}
    pd.Series(dep).to_csv(os.path.join(TAB, "depuracion.csv"), header=["valor"])
    # 1. rendimiento por operación
    filas = {op: resumen(r[r.operacion == op].duracion_ms) for op in OPS}
    tr = pd.DataFrame(filas).T.round(2); tr.index.name = "operacion"
    tr.to_csv(os.path.join(TAB, "resumen_rendimiento.csv"))
    frecuencias(r[r.operacion == "enviar"].duracion_ms, 5, 25).to_csv(os.path.join(TAB, "frecuencias_enviar.csv"), index=False)
    # Shapiro-Wilk de cada operación
    sh = {op: stats.shapiro(r[r.operacion == op].duracion_ms).pvalue for op in OPS}
    pd.Series(sh).round(4).to_csv(os.path.join(TAB, "shapiro_rendimiento.csv"), header=["p_valor"])
    # 2. disponibilidad
    n = len(d); ok = int((d.resultado == "OK").sum())
    disp = {"peticiones": n, "ok": ok, "fallidas": n - ok, "disponibilidad_pct": 100 * ok / n,
            "cota_inf_95_pct": 100 * (0.05 ** (1 / n)) if ok == n else float("nan"),
            "minutos": (pd.to_datetime(d.fecha_hora).max() - pd.to_datetime(d.fecha_hora).min()).total_seconds() / 60}
    pd.Series(disp).round(3).to_csv(os.path.join(TAB, "disponibilidad.csv"), header=["valor"])
    pd.DataFrame({"latencia": resumen(d.duracion_ms)}).T.round(2).to_csv(os.path.join(TAB, "resumen_latencia_disponibilidad.csv"))
    frecuencias(d.duracion_ms, 3, 3).to_csv(os.path.join(TAB, "frecuencias_disponibilidad.csv"), index=False)
    # figuras
    plt.rcParams.update({"font.size": 10, "axes.spines.top": False, "axes.spines.right": False})
    fig, ax = plt.subplots(figsize=(6.4, 3.6))
    ax.boxplot([r[r.operacion == o].duracion_ms for o in OPS], showmeans=True,
               medianprops=dict(color="#1f4e79"), meanprops=dict(marker="D", markerfacecolor="#c0392b", markeredgecolor="#c0392b"))
    ax.set_xticks(range(1, len(OPS) + 1)); ax.set_xticklabels([NOMBRES[o] for o in OPS])
    ax.set_ylabel("Tiempo de respuesta (ms)"); ax.set_title("Tiempo de respuesta por operación (30 repeticiones cada una)")
    ax.grid(axis="y", alpha=.3); fig.tight_layout(); fig.savefig(os.path.join(FIG, "fig1_boxplot_operaciones.png"), dpi=200); plt.close(fig)
    fe = r[r.operacion == "enviar"].duracion_ms
    fig, ax = plt.subplots(figsize=(6.4, 3.4))
    ax.hist(fe, bins=np.arange(25, 60, 5), color="#4b8bbe", edgecolor="white")
    ax.axvline(fe.mean(), color="#c0392b", ls="--", label=f"Media: {fe.mean():.1f} ms")
    ax.set_xlabel("Tiempo de respuesta (ms)"); ax.set_ylabel("Frecuencia"); ax.set_title("Distribución del tiempo al enviar un mensaje (n = 30)")
    ax.legend(frameon=False); fig.tight_layout(); fig.savefig(os.path.join(FIG, "fig2_histograma_enviar.png"), dpi=200); plt.close(fig)
    t = (pd.to_datetime(d.fecha_hora) - pd.to_datetime(d.fecha_hora).min()).dt.total_seconds() / 60
    fig, ax = plt.subplots(figsize=(6.4, 3.4))
    ax.plot(t, d.duracion_ms, lw=.8, color="#4b8bbe"); ax.axhline(d.duracion_ms.mean(), color="#c0392b", ls="--", label=f"Media: {d.duracion_ms.mean():.1f} ms")
    ax.set_xlabel("Minutos desde el inicio de la prueba"); ax.set_ylabel("Latencia (ms)")
    ax.set_title("Latencia de cada revisión durante 60 minutos (361 revisiones, 0 fallidas)")
    ax.legend(frameon=False); fig.tight_layout(); fig.savefig(os.path.join(FIG, "fig3_disponibilidad_60min.png"), dpi=200); plt.close(fig)
    print(tr.to_string()); print(dep); print(disp); print(sh)

if __name__ == "__main__":
    main()
