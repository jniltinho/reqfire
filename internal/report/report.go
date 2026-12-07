// Package report writes the run reports: CSV (summary and raw samples) and PDF.
package report

import (
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jniltinho/reqfire/internal/engine"
	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
)

// Lang picks the report language: "pt-BR" or "en".
func Lang(l string) string {
	if strings.HasPrefix(strings.ToLower(l), "pt") {
		return "pt-BR"
	}
	return "en"
}

var pt = map[string]string{
	"Acceptance criteria": "Critérios de aceite", "Acceptance criteria by level": "Critérios de aceite por nível",
	"Criterion": "Critério", "Limit": "Limite", "Worst measured": "Pior medido", "users": "usuários", "levels": "níveis",
	"No acceptance criteria were set: the run is not judged.":                                                                             "Nenhum critério de aceite foi definido: a execução não é avaliada.",
	"The test passes when every criterion is met at every level of users. The worst level is shown; the table at the end has each level.": "O teste é aprovado quando todos os critérios são cumpridos em todos os níveis de usuários. Aparece o pior nível; a tabela no fim mostra cada nível.",
	"Typical time (p50), half of the answers":                                                                                             "Tempo típico (p50), metade das respostas",
	"Time of 90% of the answers (p90)":                                                                                                    "Tempo de 90% das respostas (p90)", "Time of 95% of the answers (p95)": "Tempo de 95% das respostas (p95)",
	"Time of 99% of the answers (p99)": "Tempo de 99% das respostas (p99)", "Variation between answers (jitter)": "Variação entre respostas (jitter)",
	"Share of failed requests": "Parcela de requisições com falha", "Minimum throughput (requests/s)": "Vazão mínima (requisições/s)",
	"Typical time (p50)": "Tempo típico (p50)", "Minimum throughput": "Vazão mínima", "Jitter": "Jitter",
	"Load test report": "Relatório de teste de carga", "Run": "Execução", "Scenario": "Cenário", "Plan": "Plano",
	"Started": "Início", "Ended": "Fim", "Status": "Situação", "Verdict": "Veredito", "Mode": "Modo", "Agents": "Agentes",
	"Load test summary": "Resumo do teste de carga",
	// full report: parts, sections, headers and notes
	"Performance analysis": "Análise de desempenho",
	"Connect":              "Conexão", "Transfer": "Transf.", "TTFB %": "TTFB %", "Times in %s.": "Tempos em %s.",
	"At %s, %s%% of the time is waiting for the server (TTFB), %s%% opening connections (DNS, connect, TLS) and %s%% receiving the answer.": "Com %s, %s%% do tempo é espera pelo servidor (TTFB), %s%% abrindo conexões (DNS, conexão, TLS) e %s%% recebendo a resposta.",
	"Low level": "Baixo nível",
	"Appendix":  "Anexo",
	"How the load turned into throughput and latency, where it saturated, and whether the test itself is reliable.":                "Como a carga virou vazão e latência, onde saturou e se o próprio teste é confiável.",
	"Inside each request: the phases of the time, the whole distribution, the bytes, the bodies, the answers and the server logs.": "Dentro de cada requisição: as fases do tempo, a distribuição completa, os bytes, os corpos, as respostas e os logs do servidor.",
	"Everything the run used, so it can be reproduced, and what each measure means.":                                               "Tudo o que a execução usou, para poder ser reproduzida, e o que significa cada medida.",
	"Capacity and saturation":                                     "Capacidade e saturação",
	"Stability and load generator health":                         "Estabilidade e saúde do gerador de carga",
	"Where the time goes":                                         "Para onde vai o tempo",
	"Phases of a request per level":                               "Fases de uma requisição por nível",
	"Latency distribution per level":                              "Distribuição da latência por nível",
	"Cumulative distribution (share of answers within each time)": "Distribuição acumulada (parcela das respostas dentro de cada tempo)",
	"Payload and volume":                                          "Carga útil e volume",
	"Request bodies used":                                         "Corpos de requisição usados",
	"Run parameters":                                              "Parâmetros da execução",
	"Pass criteria configured":                                    "Critérios de aprovação configurados",
	"Glossary":                                                    "Glossário",
	"req/s change":                                                "Variação req/s",
	"Scaling":                                                     "Escala",
	"p95 change":                                                  "Variação p95",
	"In flight":                                                   "Em andamento",
	"Agent use":                                                   "Uso dos agentes",
	"Seconds":                                                     "Segundos",
	"req/s mean":                                                  "req/s média",
	"req/s min–max":                                               "req/s mín–máx",
	"req/s CV":                                                    "req/s CV",
	"p95 min/med/max":                                             "p95 mín/med/máx",
	"Error s":                                                     "Seg. c/ erro",
	"Lag ms":                                                      "Atraso ms",
	"CPU %":                                                       "CPU %",
	"DNS ms":                                                      "DNS ms",
	"Connect ms":                                                  "Conexão ms",
	"TLS ms":                                                      "TLS ms",
	"TTFB ms":                                                     "TTFB ms",
	"Transfer ms":                                                 "Transferência ms",
	"Total ms":                                                    "Total ms",
	"TTFB share":                                                  "Parcela TTFB",
	"stddev":                                                      "desvio",
	"MiB received":                                                "MiB recebidos",
	"KiB per answer":                                              "KiB por resposta",
	"Measured s":                                                  "s medidos",
	"Body":                                                        "Corpo",
	"Parameter":                                                   "Parâmetro",
	"Value":                                                       "Valor",
	"Scope":                                                       "Escopo",
	"Wall time":                                                   "Tempo total",
	"Requests per level":                                          "Requisições por nível",
	"Abort above error rate":                                      "Abortar acima da taxa de erro",
	"Log connection":                                              "Conexão de logs",
	"Version":                                                     "Versão",
	"Log query":                                                   "Consulta dos logs",
	"Request":                                                     "Requisição",
	"Expected status":                                             "Status esperado",
	"Body must contain":                                           "O corpo deve conter",
	"Correlation id":                                              "Id de correlação",
	"Outcome fields":                                              "Campos de resultado",
	"Headers (secrets masked)":                                    "Cabeçalhos (segredos mascarados)",
	"Assertions":                                                  "Verificações",
	"Origin":                                                      "Origem",
	"seconds":                                                     "segundos",
	"milliseconds":                                                "milissegundos",
	"Scaling: throughput gained ÷ load added since the previous level (100% = linear). In flight: requests being served at once, by Little's law (req/s × mean latency). Agent use: in flight ÷ agents; well below 100% means time spent outside the server (think time, client). Achieved: req/s reached ÷ target.": "Escala: vazão ganha ÷ carga adicionada desde o nível anterior (100% = linear). Em andamento: requisições sendo atendidas ao mesmo tempo, pela Lei de Little (req/s × latência média). Uso dos agentes: em andamento ÷ agentes; bem abaixo de 100% indica tempo gasto fora do servidor (pausa, cliente). Atingido: req/s alcançada ÷ alvo.",
	"Saturation from %d %s: throughput grew %s for %s more load while p95 grew %s.": "Saturação a partir de %d %s: a vazão cresceu %s para %s a mais de carga, enquanto o p95 cresceu %s.",
	"No saturation point in the levels tested: throughput kept up with the load.":   "Sem ponto de saturação nos níveis testados: a vazão acompanhou a carga.",
	"Per second, ramp-up seconds left out. req/s CV: variation of the throughput from second to second (below 0.2 is steady). Lag: how late the generator started its work (scheduling delay). CPU: the generator process, mean / max.":                                              "Por segundo, sem os segundos da rampa. req/s CV: variação da vazão de um segundo para outro (abaixo de 0,2 é estável). Atraso: quanto o gerador atrasou para começar seu trabalho (atraso de agendamento). CPU: o processo do gerador, média / máx.",
	"The load generator was under pressure (lag up to %s ms, CPU up to %s%%): part of the latency may be on the client side. Use fewer agents per generator or a bigger machine.":                                                                                                    "O gerador de carga ficou sob pressão (atraso de até %s ms, CPU de até %s%%): parte da latência pode estar no cliente. Use menos agentes por gerador ou uma máquina maior.",
	"The load generator kept up (lag up to %s ms, CPU up to %s%%): the latencies measured are the server's.":                                                                                                                                                                         "O gerador de carga deu conta (atraso de até %s ms, CPU de até %s%%): as latências medidas são do servidor.",
	"Means of each phase. DNS, connect and TLS are paid only on new connections (keep-alive reuses them). TTFB: from sending the request to the first byte of the answer, i.e. the server's work plus the network; its share of the total shows how much of the time is the server.": "Médias de cada fase. DNS, conexão e TLS só pesam em conexões novas (o keep-alive as reaproveita). TTFB: do envio da requisição ao primeiro byte da resposta, ou seja, o trabalho do servidor mais a rede; sua parcela no total mostra quanto do tempo é do servidor.",
	"Times in %s. CV = stddev ÷ mean (above 1: very irregular). IQR = p75 − p25. p99−p50: the tail. Jitter: mean difference between consecutive latencies of one agent.":                                                                                                             "Tempos em %s. CV = desvio ÷ média (acima de 1: muito irregular). IQR = p75 − p25. p99−p50: a cauda. Jitter: diferença média entre latências consecutivas de um agente.",
	"The time within which 50%, 90%, 95% or 99% of the answers came. p95 is the usual service goal.":                                                                                                                                                                                 "O tempo dentro do qual chegaram 50%, 90%, 95% ou 99% das respostas. O p95 é a meta de serviço mais usada.",
	"Mean difference between consecutive latencies of one agent: how irregular the answers are.":                                                                                                                                                                                     "Diferença média entre latências consecutivas de um agente: o quanto as respostas são irregulares.",
	"Coefficient of variation, stddev ÷ mean. Below 0.5 is regular; above 1 very irregular.":                                                                                                                                                                                         "Coeficiente de variação, desvio ÷ média. Abaixo de 0,5 é regular; acima de 1, muito irregular.",
	"Interquartile range, p75 − p25: the spread of the typical answers.":                                                                                                                                                                                                             "Intervalo interquartil, p75 − p25: a dispersão das respostas típicas.",
	"Time to first byte: from the request sent to the first byte of the answer (server work + network).":                                                                                                                                                                             "Tempo até o primeiro byte: do envio da requisição ao primeiro byte da resposta (trabalho do servidor + rede).",
	"Throughput (req/s)": "Vazão (req/s)",
	"Measured requests divided by the measured time of the level.":                                 "Requisições medidas divididas pelo tempo medido do nível.",
	"Requests sent during the ramp-up: they reach the server but are left out of every statistic.": "Requisições enviadas durante a rampa de subida: chegam ao servidor, mas ficam fora de todas as estatísticas.",
	"Little's law": "Lei de Little",
	"Requests in flight = throughput × mean latency.":                                             "Requisições em andamento = vazão × latência média.",
	"Throughput gained ÷ load added between two levels; 100% is linear, under 50% is saturation.": "Vazão ganha ÷ carga adicionada entre dois níveis; 100% é linear, abaixo de 50% é saturação.",
	"Dropped (rate mode)": "Descartadas (modo taxa)",
	"Requests not sent because every agent was busy at the cap, or the generator was over 1 s late.": "Requisições não enviadas porque todos os agentes estavam ocupados no limite, ou o gerador atrasou mais de 1 s.",
	"Generator lag": "Atraso do gerador",
	"How late the load generator started scheduled work; high lag means the client, not the server, limited the test.": "Quanto o gerador de carga atrasou o trabalho agendado; atraso alto indica que o cliente, e não o servidor, limitou o teste.",
	"Summary": "Resumo", "Key findings": "Principais resultados",
	"Requests sent": "Requisições enviadas", "Warm-up": "Aquecimento", "Appendix: latency detail": "Anexo: detalhes da latência",
	"%d requests measured, %d errors (%s).":                                                          "%d requisições medidas, %d erros (%s).",
	"The server received %d: %d more were sent during the ramp-up and are not measured.":             "O servidor recebeu %d: outras %d foram enviadas durante a rampa de subida e não entram nas medidas.",
	"Highest throughput: %s req/s at %d %s.":                                                         "Maior vazão: %s req/s com %d %s.",
	"Worst p95: %s %s at %d %s.":                                                                     "Pior p95: %s %s com %d %s.",
	"p95 from the first to the last level: %s → %s %s (×%s).":                                        "p95 do primeiro ao último nível: %s → %s %s (×%s).",
	"%d requests were dropped: the target rate was not reached.":                                     "%d requisições foram descartadas: a taxa alvo não foi atingida.",
	"Server logs: %d documents for %d requests sent (the log window has a margin of a few seconds).": "Logs do servidor: %d documentos para %d requisições enviadas (a janela dos logs tem margem de alguns segundos).",
	"TTFB: time to the first byte of the answer. IQR: p75 − p25. Warm-up: requests sent during the ramp-up, received by the server but left out of the statistics.": "TTFB: tempo até o primeiro byte da resposta. IQR: p75 − p25. Aquecimento: requisições enviadas durante a rampa de subida, recebidas pelo servidor mas fora das estatísticas.",
	"Requests": "Requisições", "sent": "enviadas", "in warm-up": "no aquecimento", "Errors": "Erros", "Error rate": "Taxa de erro", "Duration": "Duração", "Started by": "Iniciado por",
	"Summary per level": "Resumo por nível", "Latency percentiles per level": "Percentis de latência por nível",
	"Latency over time": "Latência ao longo do tempo", "Throughput over time": "Vazão ao longo do tempo",
	"Latency distribution": "Distribuição da latência", "SLO checks": "Verificações de SLO", "Metric": "Métrica",
	"Threshold": "Limite", "Measured": "Medido", "Result": "Resultado", "passed": "aprovado", "failed": "reprovado",
	"not evaluated": "não avaliado", "done": "concluída", "aborted": "abortada", "cancelled": "cancelada",
	"interrupted": "interrompida", "running": "em execução", "queued": "na fila", "Warnings": "Avisos",
	"Server logs": "Logs do servidor", "Server timing": "Tempo no servidor", "Client vs server": "Cliente x servidor",
	"Log documents": "Documentos de log", "Top errors": "Principais erros", "Outcomes": "Resultados de negócio", "others": "outros",
	"Page": "Página", "of": "de", "Generated": "Gerado em", "Notes": "Observações", "Target": "Alvo",
	"Errors by class": "Erros por classe", "requests/s": "requisições/s", "Level": "Nível", "Count": "Quantidade",
	"Matched requests": "Requisições correlacionadas", "Overhead (client − server)": "Sobrecarga (cliente − servidor)",
	"load": "carga", "latency": "latência", "Configuration": "Configuração", "Ramp-up": "Rampa", "Think time": "Pausa",
	"Interval": "Intervalo", "Timeout": "Tempo limite", "Keep-alive": "Keep-alive", "yes": "sim", "no": "não",
	"Label": "Rótulo", "Reason": "Motivo", "Phases (mean)": "Fases (média)", "Class": "Classe", "Detail": "Detalhe", "Field": "Campo", "Values": "Valores",
	"Max agents": "Máx. de agentes", "rate": "taxa", "Rate per level": "Taxa por nível", "Achieved": "Atingido",
	"Dropped requests": "Requisições descartadas", "Peak agents": "Pico de agentes",
	"Dropped requests (rate not reached)": "Requisições descartadas (taxa não atingida)",
	"Message":                             "Mensagem", "Type": "Tipo", "Method": "Método", "Weight": "Peso", "Bodies": "Corpos", "Auth": "Autenticação", "Status codes": "Códigos de status",
}

// T translates an English label.
func T(lang, s string) string {
	if lang == "pt-BR" {
		if v, ok := pt[s]; ok {
			return v
		}
	}
	return s
}

// ms formats µs as milliseconds.
func ms(us int64) string {
	return strconv.FormatFloat(float64(us)/1000, 'f', 1, 64)
}

// safe defuses spreadsheet formulas in text cells.
func safe(s string) string {
	if s != "" && strings.ContainsAny(s[:1], "=+-@\t\r") {
		return "'" + s
	}
	return s
}

// SummaryCSV writes one row per level and scenario.
func SummaryCSV(w io.Writer, d *service.RunDetail) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"run", "label", "scenario", "level", "agents", "requests", "errors", "error_rate", "rps",
		"min_ms", "mean_ms", "p50_ms", "p90_ms", "p95_ms", "p99_ms", "max_ms", "stddev_ms", "cv", "iqr_ms", "spread_ms", "jitter_ms",
		"ttfb_p50_ms", "ttfb_p95_ms", "ttfb_jitter_ms", "dns_mean_ms", "connect_mean_ms", "tls_mean_ms", "transfer_mean_ms",
		"missed_intervals", "warmup", "statuses", "errors_by", "target_rps", "dropped", "peak_agents"})
	for _, l := range d.Levels {
		s := l.Stats
		name := l.Scenario
		if name == "" {
			name = "(all)"
		}
		_ = cw.Write([]string{strconv.Itoa(int(d.Run.ID)), safe(d.Run.Label), safe(name), strconv.Itoa(l.Level), strconv.Itoa(l.Agents),
			strconv.FormatInt(s.Requests, 10), strconv.FormatInt(s.Errors, 10), strconv.FormatFloat(s.ErrorRate, 'f', 4, 64),
			strconv.FormatFloat(s.RPS, 'f', 2, 64), ms(s.Min), ms(s.Mean), ms(s.P50), ms(s.P90), ms(s.P95), ms(s.P99), ms(s.Max),
			ms(s.StdDev), strconv.FormatFloat(s.CV, 'f', 3, 64), ms(s.IQR), ms(s.Spread), ms(s.Jitter), ms(s.TTFBP50), ms(s.TTFBP95),
			ms(s.TTFBJitter), ms(s.DNSMean), ms(s.ConnectMean), ms(s.TLSMean), ms(s.TransferMean), strconv.FormatInt(s.Missed, 10),
			strconv.FormatInt(s.Warmup, 10), safe(kv(s.Statuses)), safe(kv(s.ErrorsBy)), rateCell(s.TargetRPS > 0, strconv.FormatFloat(s.TargetRPS, 'f', 0, 64)),
			rateCell(s.TargetRPS > 0, strconv.FormatInt(s.Dropped, 10)), rateCell(s.TargetRPS > 0, strconv.Itoa(s.PeakAgents))})
	}
	cw.Flush()
	return cw.Error()
}

// rateCell leaves the rate columns empty for agent runs and per-scenario rows.
func rateCell(ok bool, v string) string {
	if ok {
		return v
	}
	return ""
}

func kv(m map[string]int64) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s:%d", k, m[k])
	}
	return strings.Join(parts, " ")
}

// SecondsCSV writes the per-second series.
func SecondsCSV(w io.Writer, rows []model.RunSecond) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"second", "level", "agents", "scenario", "requests", "errors", "p50_ms", "p90_ms", "p95_ms", "p99_ms",
		"min_ms", "max_ms", "mean_ms", "jitter_ms", "ttfb_ms", "generator_lag_ms", "cpu", "dropped"})
	for _, r := range rows {
		sc := r.Scenario
		if sc == "" {
			sc = "(all)"
		}
		_ = cw.Write([]string{strconv.Itoa(r.Second), strconv.Itoa(r.Level), strconv.Itoa(r.Agents), safe(sc), strconv.FormatInt(r.Count, 10),
			strconv.FormatInt(r.Errors, 10), ms(r.P50), ms(r.P90), ms(r.P95), ms(r.P99), ms(r.Min), ms(r.Max), ms(r.Mean), ms(r.Jitter),
			ms(r.TTFB), ms(r.Lag), strconv.FormatFloat(r.CPU, 'f', 3, 64), strconv.FormatInt(r.Dropped, 10)})
	}
	cw.Flush()
	return cw.Error()
}

// SamplesHeader starts the raw samples CSV; SampleRow writes one.
func SamplesHeader(cw *csv.Writer) error {
	return cw.Write([]string{"seq", "at_ms", "level", "agents", "scenario", "agent", "variant", "status", "error_class", "error_detail",
		"dns_ms", "connect_ms", "tls_ms", "ttfb_ms", "total_ms", "bytes", "warmup", "correlation_id"})
}

// SampleRow writes one raw sample.
func SampleRow(cw *csv.Writer, s *model.Sample) error {
	return cw.Write([]string{strconv.FormatInt(s.Seq, 10), strconv.FormatInt(s.At, 10), strconv.Itoa(s.Level), strconv.Itoa(s.Agents),
		safe(s.Scenario), strconv.Itoa(s.Agent), safe(s.Variant), strconv.Itoa(s.Status), s.ErrClass, safe(s.Detail), ms(s.DNS),
		ms(s.Connect), ms(s.TLS), ms(s.TTFB), ms(s.Total), strconv.FormatInt(s.Bytes, 10), strconv.FormatBool(s.Warmup), safe(s.Corr)})
}

// CompareCSV writes a comparison.
func CompareCSV(w io.Writer, c *service.Comparison) error {
	cw := csv.NewWriter(w)
	head := []string{"agents"}
	if c.Rate {
		head[0] = "rps_level"
	}
	head = append(head, "occurrence")
	for _, r := range c.Runs {
		id := strconv.Itoa(int(r.ID))
		head = append(head, "run"+id+"_requests", "run"+id+"_error_rate", "run"+id+"_rps", "run"+id+"_p50_ms", "run"+id+"_p95_ms",
			"run"+id+"_p99_ms", "run"+id+"_jitter_ms", "run"+id+"_delta_p95_pct")
	}
	_ = cw.Write(head)
	for _, row := range c.Rows {
		rec := []string{strconv.Itoa(row.Agents), strconv.Itoa(row.Occurrence + 1)}
		for i, s := range row.Stats {
			if s == nil {
				rec = append(rec, "", "", "", "", "", "", "", "")
				continue
			}
			delta := ""
			if row.DeltaP95[i] != nil {
				delta = strconv.FormatFloat(*row.DeltaP95[i], 'f', 1, 64)
			}
			rec = append(rec, strconv.FormatInt(s.Requests, 10), strconv.FormatFloat(s.ErrorRate, 'f', 4, 64), strconv.FormatFloat(s.RPS, 'f', 2, 64),
				ms(s.P50), ms(s.P95), ms(s.P99), ms(s.Jitter), delta)
		}
		_ = cw.Write(rec)
	}
	cw.Flush()
	return cw.Error()
}

func dur(d engine.Dur) string {
	if d == 0 {
		return "—"
	}
	return time.Duration(d).String()
}

// Ms formats µs as milliseconds (for the command line).
func Ms(us int64) string { return ms(us) }
