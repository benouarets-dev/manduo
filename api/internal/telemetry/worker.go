package telemetry

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type Worker struct {
	cycles *prometheus.CounterVec
	lastOK *prometheus.GaugeVec
	jobs   *prometheus.CounterVec
}

func NewWorker(reg prometheus.Registerer) *Worker {
	w := &Worker{
		cycles: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "manduo_worker_cycles_total",
			Help: "Completed worker iterations, including idle polls and operational errors.",
		}, []string{"queue", "result"}),
		lastOK: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "manduo_worker_last_success_timestamp_seconds",
			Help: "Unix time of the last worker iteration without an operational error.",
		}, []string{"queue"}),
		jobs: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "manduo_worker_jobs_total",
			Help: "Recorded synchronization and delivery outcomes.",
		}, []string{"queue", "result"}),
	}
	reg.MustRegister(w.cycles, w.lastOK, w.jobs)
	for _, queue := range []string{"sevdesk", "webhook", "jobs", "automation"} {
		for _, result := range []string{"idle", "worked", "error"} {
			w.cycles.WithLabelValues(queue, result)
		}
		w.lastOK.WithLabelValues(queue)
	}
	for _, result := range []string{"success", "failed"} {
		w.jobs.WithLabelValues("sevdesk", result)
	}
	for _, result := range []string{"delivered", "retry", "failed"} {
		w.jobs.WithLabelValues("webhook", result)
	}
	for _, result := range []string{"done", "retry", "failed"} {
		w.jobs.WithLabelValues("jobs", result)
	}
	return w
}

func (w *Worker) Cycle(queue string, worked bool, err error) {
	if w == nil {
		return
	}
	result := "idle"
	switch {
	case err != nil:
		result = "error"
	case worked:
		result = "worked"
	}
	w.cycles.WithLabelValues(queue, result).Inc()
	if err == nil {
		w.lastOK.WithLabelValues(queue).SetToCurrentTime()
	}
}

func (w *Worker) Outcome(queue, result string) {
	if w != nil {
		w.jobs.WithLabelValues(queue, result).Inc()
	}
}

type WebhookBacklog struct {
	read    func(context.Context) (int64, float64, error)
	due     *prometheus.Desc
	oldest  *prometheus.Desc
	success *prometheus.Desc
}

func NewWebhookBacklog(read func(context.Context) (int64, float64, error)) *WebhookBacklog {
	return &WebhookBacklog{
		read:    read,
		due:     prometheus.NewDesc("manduo_webhook_due", "Active webhook deliveries currently eligible to be claimed.", nil, nil),
		oldest:  prometheus.NewDesc("manduo_webhook_oldest_due_seconds", "Seconds since the oldest eligible delivery became due.", nil, nil),
		success: prometheus.NewDesc("manduo_webhook_backlog_query_success", "Whether the last backlog query in this scrape succeeded.", nil, nil),
	}
}

func (b *WebhookBacklog) Describe(ch chan<- *prometheus.Desc) {
	ch <- b.due
	ch <- b.oldest
	ch <- b.success
}

func (b *WebhookBacklog) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	count, oldest, err := b.read(ctx)
	if err != nil {
		ch <- prometheus.MustNewConstMetric(b.success, prometheus.GaugeValue, 0)
		return
	}
	ch <- prometheus.MustNewConstMetric(b.success, prometheus.GaugeValue, 1)
	ch <- prometheus.MustNewConstMetric(b.due, prometheus.GaugeValue, float64(count))
	ch <- prometheus.MustNewConstMetric(b.oldest, prometheus.GaugeValue, oldest)
}
