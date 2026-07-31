// Copyright 2026 The flag-edge Authors. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package metrics

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/sebas/flag-edge/pkg/flag"
)

// Handler handles HTTP requests for metrics endpoints
type Handler struct {
	store StoreAPI
}

type StoreAPI interface {
	RecordExposure(userID, flagKey, variant string)
	RecordConversion(userID, flagKey, variant string, value float64)
	GetMetricSummary(flagKey string) *flag.MetricSummary
	GetAllMetricSummaries() []*flag.MetricSummary
	GetExperimentResult(flagKey string) *flag.ExperimentResult
	GetRecentEvents(limit int) []flag.MetricEvent
	GetFlagsWithMetrics() []string
}

// NewHandler creates a new metrics handler
func NewHandler(store StoreAPI) *Handler {
	return &Handler{store: store}
}

// RegisterRoutes registers metrics routes on the given router
func (h *Handler) RegisterRoutes(r *mux.Router) {
	// Public dashboard
	r.HandleFunc("/metrics/dashboard", h.dashboard).Methods(http.MethodGet)

	// Metrics API (public for SDK reporting)
	r.HandleFunc("/metrics/events", h.recordEvent).Methods(http.MethodPost)
	r.HandleFunc("/metrics/summary", h.getSummary).Methods(http.MethodGet)
	r.HandleFunc("/metrics/summary/{flagKey}", h.getFlagSummary).Methods(http.MethodGet)
	r.HandleFunc("/metrics/experiment/{flagKey}", h.getExperiment).Methods(http.MethodGet)
	r.HandleFunc("/metrics/events/recent", h.getRecentEvents).Methods(http.MethodGet)
}

// dashboard serves the HTML dashboard with inline JS/CSS
func (h *Handler) dashboard(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write([]byte(dashboardHTML))
}

// dashboardHTML is the inline HTML/CSS/JS for the metrics dashboard
const dashboardHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>flag-edge | A/B Metrics Dashboard</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; background: #0f172a; color: #e2e8f0; min-height: 100vh; }
        .container { max-width: 1200px; margin: 0 auto; padding: 2rem; }
        header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 2rem; padding-bottom: 1rem; border-bottom: 1px solid #334155; }
        h1 { font-size: 1.5rem; color: #f8fafc; }
        .badge { background: #3b82f6; padding: 0.25rem 0.75rem; border-radius: 9999px; font-size: 0.75rem; font-weight: 600; }
        .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: 1rem; margin-bottom: 2rem; }
        .card { background: #1e293b; border-radius: 0.75rem; padding: 1.5rem; border: 1px solid #334155; }
        .card-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 1rem; }
        .card-title { font-size: 0.875rem; color: #94a3b8; text-transform: uppercase; letter-spacing: 0.05em; }
        .card-value { font-size: 2rem; font-weight: 700; color: #f8fafc; }
        .card-sub { font-size: 0.875rem; color: #94a3b8; margin-top: 0.5rem; }
        .table-container { overflow-x: auto; }
        table { width: 100%; border-collapse: collapse; }
        th, td { padding: 0.75rem 1rem; text-align: left; border-bottom: 1px solid #334155; }
        th { font-size: 0.75rem; color: #94a3b8; text-transform: uppercase; letter-spacing: 0.05em; font-weight: 600; }
        td { font-size: 0.875rem; }
        .flag-key { font-family: monospace; color: #3b82f6; }
        .status { display: inline-flex; align-items: center; gap: 0.375rem; padding: 0.25rem 0.5rem; border-radius: 0.375rem; font-size: 0.75rem; font-weight: 600; }
        .status.sig { background: #166534; color: #86efac; }
        .status.no-sig { background: #854d0e; color: #fde047; }
        .status.winner { background: #3b82f6; color: #dbeafe; }
        .btn { display: inline-flex; align-items: center; gap: 0.5rem; padding: 0.5rem 1rem; border-radius: 0.5rem; font-size: 0.875rem; font-weight: 500; cursor: pointer; border: none; transition: all 0.2s; }
        .btn-primary { background: #3b82f6; color: white; }
        .btn-primary:hover { background: #2563eb; }
        .btn-secondary { background: #334155; color: #e2e8f0; }
        .btn-secondary:hover { background: #475569; }
        .refresh-info { font-size: 0.75rem; color: #64748b; margin-top: 1rem; text-align: center; }
        .empty { text-align: center; padding: 3rem; color: #64748b; }
        .empty-icon { font-size: 3rem; margin-bottom: 1rem; }
        .variant-badge { padding: 0.125rem 0.5rem; border-radius: 0.25rem; font-size: 0.75rem; font-weight: 600; }
        .variant-badge.control { background: #475569; color: #e2e8f0; }
        .variant-badge.treatment { background: #7c3aed; color: #ede9fe; }
        .uplift { font-weight: 600; }
        .uplift.positive { color: #22c55e; }
        .uplift.negative { color: #ef4444; }
        .uplift.neutral { color: #94a3b8; }
        .p-value { font-family: monospace; font-size: 0.75rem; color: #94a3b8; }
        .tabs { display: flex; gap: 0.5rem; margin-bottom: 1rem; }
        .tab { padding: 0.5rem 1rem; border-radius: 0.5rem; font-size: 0.875rem; cursor: pointer; background: transparent; border: none; color: #94a3b8; }
        .tab.active { background: #334155; color: #f8fafc; }
        .tab:hover:not(.active) { background: #1e293b; }
        .controls { display: flex; gap: 0.5rem; align-items: center; }
        #error-msg { background: #7f1d1d; color: #fca5a5; padding: 1rem; border-radius: 0.5rem; margin-bottom: 1rem; display: none; }
    </style>
</head>
<body>
    <div class="container">
        <header>
            <div style="display: flex; align-items: center; gap: 1rem;">
                <h1>⚡ flag-edge</h1>
                <span class="badge">V3</span>
            </div>
            <div class="controls">
                <button class="btn btn-secondary" onclick="refreshData()">↻ Refresh</button>
            </div>
        </header>

        <div id="error-msg"></div>

        <div id="loading" style="text-align: center; padding: 2rem; color: #64748b;">
            Loading metrics...
        </div>

        <div id="content" style="display: none;">
            <div class="tabs">
                <button class="tab active" onclick="showTab('overview')">Overview</button>
                <button class="tab" onclick="showTab('experiments')">Experiments</button>
                <button class="tab" onclick="showTab('events')">Recent Events</button>
            </div>

            <div id="tab-overview">
                <div class="grid">
                    <div class="card">
                        <div class="card-title">Total Experiments</div>
                        <div class="card-value" id="stat-experiments">-</div>
                        <div class="card-sub">active flags tracked</div>
                    </div>
                    <div class="card">
                        <div class="card-title">Total Exposures</div>
                        <div class="card-value" id="stat-exposures">-</div>
                        <div class="card-sub">across all variants</div>
                    </div>
                    <div class="card">
                        <div class="card-title">Total Conversions</div>
                        <div class="card-value" id="stat-conversions">-</div>
                        <div class="card-sub">goal completions</div>
                    </div>
                    <div class="card">
                        <div class="card-title">Avg. Conversion Rate</div>
                        <div class="card-value" id="stat-cvr">-</div>
                        <div class="card-sub">overall CVR</div>
                    </div>
                </div>

                <div class="card">
                    <div class="card-header">
                        <span class="card-title">Flag Metrics</span>
                    </div>
                    <div class="table-container">
                        <table id="metrics-table">
                            <thead>
                                <tr>
                                    <th>Flag Key</th>
                                    <th>Exposures</th>
                                    <th>Conversions</th>
                                    <th>Conv. Rate</th>
                                </tr>
                            </thead>
                            <tbody id="metrics-body"></tbody>
                        </table>
                    </div>
                </div>
            </div>

            <div id="tab-experiments" style="display: none;">
                <div class="grid" id="experiment-cards"></div>
            </div>

            <div id="tab-events" style="display: none;">
                <div class="card">
                    <div class="card-header">
                        <span class="card-title">Recent Events</span>
                        <select id="events-limit" onchange="loadEvents()" style="background: #334155; color: #e2e8f0; border: none; padding: 0.5rem; border-radius: 0.375rem;">
                            <option value="20">Last 20</option>
                            <option value="50">Last 50</option>
                            <option value="100" selected>Last 100</option>
                        </select>
                    </div>
                    <div class="table-container">
                        <table>
                            <thead>
                                <tr>
                                    <th>Timestamp</th>
                                    <th>Type</th>
                                    <th>Flag</th>
                                    <th>User</th>
                                    <th>Variant</th>
                                    <th>Value</th>
                                </tr>
                            </thead>
                            <tbody id="events-body"></tbody>
                        </table>
                    </div>
                </div>
            </div>

            <div class="refresh-info" id="last-updated"></div>
        </div>

        <div id="empty-state" class="empty" style="display: none;">
            <div class="empty-icon">📊</div>
            <p>No metrics data yet</p>
            <p style="font-size: 0.875rem; margin-top: 0.5rem;">Start your A/B experiments to see results here</p>
            <button class="btn btn-primary" style="margin-top: 1rem;" onclick="loadSummary()">Refresh</button>
        </div>
    </div>

    <script>
        var API_BASE = '';
        var lastUpdate = null;

        function refreshData() {
            loadSummary();
            loadExperiments();
            loadEvents();
            lastUpdate = new Date();
            document.getElementById('last-updated').textContent = 'Last updated: ' + lastUpdate.toLocaleTimeString();
        }

        function showTab(tab) {
            var tabs = document.querySelectorAll('.tab');
            for (var i = 0; i < tabs.length; i++) { tabs[i].classList.remove('active'); }
            var contents = document.querySelectorAll('[id^="tab-"]');
            for (var j = 0; j < contents.length; j++) { contents[j].style.display = 'none'; }
            document.getElementById('tab-' + tab).style.display = 'block';
            event.target.classList.add('active');
        }

        function loadSummary() {
            fetch(API_BASE + '/metrics/summary')
                .then(function(res) { return res.json(); })
                .then(function(data) {
                    document.getElementById('loading').style.display = 'none';
                    if (data.length === 0) {
                        document.getElementById('empty-state').style.display = 'block';
                        document.getElementById('content').style.display = 'none';
                        return;
                    }
                    document.getElementById('empty-state').style.display = 'none';
                    document.getElementById('content').style.display = 'block';

                    var totalExp = 0, totalConv = 0;
                    for (var k = 0; k < data.length; k++) {
                        totalExp += data[k].exposures;
                        totalConv += data[k].conversions;
                    }
                    var avgCVR = totalExp > 0 ? (totalConv / totalExp * 100).toFixed(2) : '0.00';

                    document.getElementById('stat-experiments').textContent = data.length;
                    document.getElementById('stat-exposures').textContent = formatNum(totalExp);
                    document.getElementById('stat-conversions').textContent = formatNum(totalConv);
                    document.getElementById('stat-cvr').textContent = avgCVR + '%';

                    var tbody = document.getElementById('metrics-body');
                    tbody.innerHTML = '';
                    for (var m = 0; m < data.length; m++) {
                        var row = tbody.insertRow();
                        row.innerHTML = '<td><span class="flag-key">' + data[m].flagKey + '</span></td>' +
                            '<td>' + formatNum(data[m].exposures) + '</td>' +
                            '<td>' + formatNum(data[m].conversions) + '</td>' +
                            '<td>' + data[m].conversionRate.toFixed(2) + '%</td>';
                    }
                })
                .catch(function(e) { showError(e.message); });
        }

        function loadExperiments() {
            fetch(API_BASE + '/metrics/summary')
                .then(function(res) { return res.json(); })
                .then(function(summaries) {
                    var container = document.getElementById('experiment-cards');
                    container.innerHTML = '';
                    var promises = [];
                    for (var i = 0; i < summaries.length; i++) {
                        (function(flagKey) {
                            promises.push(
                                fetch(API_BASE + '/metrics/experiment/' + encodeURIComponent(flagKey))
                                    .then(function(res) { return res.json(); })
                                    .then(function(exp) {
                                        var uplift = exp.relativeUplift;
                                        var upliftClass = uplift > 5 ? 'positive' : uplift < -5 ? 'negative' : 'neutral';
                                        var upliftSign = uplift >= 0 ? '+' : '';
                                        var winnerHtml = exp.winner ? '<span class="status winner">Winner: ' + exp.winner + '</span>' : '';
                                        var sampleWarning = !exp.sampleSizeOK ? '<div style="margin-top: 0.5rem; font-size: 0.75rem; color: #fde047;">⚠ Small sample size - results may not be reliable</div>' : '';

                                        var variantsHtml = '';
                                        for (var v = 0; v < exp.variants.length; v++) {
                                            var variant = exp.variants[v];
                                            variantsHtml += '<div style="padding: 1rem; background: #0f172a; border-radius: 0.5rem;">' +
                                                '<div style="display: flex; align-items: center; gap: 0.5rem; margin-bottom: 0.5rem;">' +
                                                '<span class="variant-badge ' + variant.name + '">' + variant.name + '</span></div>' +
                                                '<div style="font-size: 1.25rem; font-weight: 600;">' + variant.conversionRate.toFixed(2) + '%</div>' +
                                                '<div style="font-size: 0.75rem; color: #94a3b8;">' +
                                                formatNum(variant.exposures) + ' exposures / ' + formatNum(variant.conversions) + ' conv.</div></div>';
                                        }

                                        container.innerHTML += '<div class="card">' +
                                            '<div class="card-header"><span class="card-title">' + exp.flagKey + '</span>' + winnerHtml + '</div>' +
                                            '<div style="display: grid; grid-template-columns: 1fr 1fr; gap: 1rem; margin-bottom: 1rem;">' + variantsHtml + '</div>' +
                                            '<div style="display: flex; justify-content: space-between; align-items: center; padding-top: 1rem; border-top: 1px solid #334155;">' +
                                            '<div><span class="uplift ' + upliftClass + '">' + upliftSign + uplift.toFixed(1) + '%</span>' +
                                            '<span style="color: #94a3b8; font-size: 0.75rem;">vs control</span></div>' +
                                            '<div style="text-align: right;"><span class="status ' + (exp.statisticalSig ? 'sig' : 'no-sig') + '">' +
                                            (exp.statisticalSig ? '✓ Significant' : '○ Not significant') + '</span>' +
                                            '<div class="p-value">p=' + exp.pValue.toFixed(4) + '</div></div></div>' + sampleWarning + '</div>';
                                    })
                            );
                        })(summaries[i].flagKey);
                    }
                    Promise.all(promises).then(function() {
                        if (summaries.length === 0) {
                            container.innerHTML = '<div class="empty"><div class="empty-icon">🧪</div><p>No experiments yet</p></div>';
                        }
                    });
                })
                .catch(function(e) { showError(e.message); });
        }

        function loadEvents() {
            var limit = document.getElementById('events-limit').value;
            fetch(API_BASE + '/metrics/events/recent?limit=' + limit)
                .then(function(res) { return res.json(); })
                .then(function(events) {
                    var tbody = document.getElementById('events-body');
                    if (events.length === 0) {
                        tbody.innerHTML = '<tr><td colspan="6" style="text-align: center; color: #64748b;">No events recorded</td></tr>';
                        return;
                    }
                    tbody.innerHTML = '';
                    for (var i = 0; i < events.length; i++) {
                        var e = events[i];
                        var valueStr = e.value ? '$' + e.value.toFixed(2) : '-';
                        var row = tbody.insertRow();
                        row.innerHTML = '<td>' + new Date(e.timestamp).toLocaleString() + '</td>' +
                            '<td>' + e.eventType + '</td>' +
                            '<td><span class="flag-key">' + e.flagKey + '</span></td>' +
                            '<td>' + e.userId.substring(0, 12) + '...</td>' +
                            '<td><span class="variant-badge ' + e.variant + '">' + e.variant + '</span></td>' +
                            '<td>' + valueStr + '</td>';
                    }
                })
                .catch(function(e) { showError(e.message); });
        }

        function formatNum(n) {
            if (n >= 1000000) return (n / 1000000).toFixed(1) + 'M';
            if (n >= 1000) return (n / 1000).toFixed(1) + 'K';
            return n.toString();
        }

        function showError(msg) {
            var el = document.getElementById('error-msg');
            el.textContent = 'Error: ' + msg;
            el.style.display = 'block';
            setTimeout(function() { el.style.display = 'none'; }, 5000);
        }

        // Initial load
        loadSummary();

        // Auto-refresh every 30 seconds
        setInterval(refreshData, 30000);
    </script>
</body>
</html>`

// recordEvent handles POST /metrics/events to record exposure or conversion events
func (h *Handler) recordEvent(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventType string  `json:"eventType"`
		UserID    string  `json:"userId"`
		FlagKey   string  `json:"flagKey"`
		Variant   string  `json:"variant"`
		Value     float64 `json:"value"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	if req.UserID == "" || req.FlagKey == "" || req.Variant == "" {
		http.Error(w, "userId, flagKey, and variant are required", http.StatusBadRequest)
		return
	}

	if err := ValidateVariant(req.Variant); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	switch req.EventType {
	case string(flag.MetricEventExposure):
		h.store.RecordExposure(req.UserID, req.FlagKey, req.Variant)
	case string(flag.MetricEventConversion):
		h.store.RecordConversion(req.UserID, req.FlagKey, req.Variant, req.Value)
	default:
		http.Error(w, fmt.Sprintf("invalid eventType: must be 'exposure' or 'conversion'"), http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"status": "recorded"})
}

// getSummary handles GET /metrics/summary - returns all metric summaries
func (h *Handler) getSummary(w http.ResponseWriter, r *http.Request) {
	summaries := h.store.GetAllMetricSummaries()
	json.NewEncoder(w).Encode(summaries)
}

// getFlagSummary handles GET /metrics/summary/{flagKey}
func (h *Handler) getFlagSummary(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["flagKey"]
	summary := h.store.GetMetricSummary(key)
	if summary == nil {
		http.Error(w, "no metrics found for flag", http.StatusNotFound)
		return
	}
	json.NewEncoder(w).Encode(summary)
}

// getExperiment handles GET /metrics/experiment/{flagKey}
func (h *Handler) getExperiment(w http.ResponseWriter, r *http.Request) {
	key := mux.Vars(r)["flagKey"]
	result := h.store.GetExperimentResult(key)
	if result == nil {
		http.Error(w, "no experiment data found for flag", http.StatusNotFound)
		return
	}
	json.NewEncoder(w).Encode(result)
}

// getRecentEvents handles GET /metrics/events/recent
func (h *Handler) getRecentEvents(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	limit := 100
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}
	if limit > 1000 {
		limit = 1000
	}

	events := h.store.GetRecentEvents(limit)
	json.NewEncoder(w).Encode(events)
}

// Suppress unused import warnings
var _ = fmt.Sprintf("%.2f", math.Pi)
var _ = flag.ExperimentResult{}
