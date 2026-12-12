package monitoring

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var Runs = promauto.NewCounterVec(prometheus.CounterOpts{Name: "forgedata_runs_total", Help: "按状态统计执行次数"}, []string{"status"})
var Tokens = promauto.NewCounterVec(prometheus.CounterOpts{Name: "forgedata_model_tokens_total", Help: "模型输入和输出 Token 数量"}, []string{"direction"})
var Queries = promauto.NewCounterVec(prometheus.CounterOpts{Name: "forgedata_queries_total", Help: "按缓存命中情况统计查询次数"}, []string{"hit"})
