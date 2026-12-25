package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/common/log"
)

const (
	metricPrefix = "liquidctl"

	envPort     = "LIQUIDCTL_EXPORTER_PORT"
	envInterval = "LIQUIDCTL_EXPORTER_INTERVAL"
	envPath     = "LIQUIDCTL_EXPORTER_PATH"
)

var (
	defaultPort      = "9530"
	defaultInterval  = "10"
	defaultLiquidCMD = "/usr/local/bin/liquidctl"
)

// deviceAddress accepts the address as a string or a number, because
// liquidctl reports numeric addresses for some devices.
type deviceAddress string

func (a *deviceAddress) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*a = deviceAddress(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err == nil {
		*a = deviceAddress(n.String())
		return nil
	}
	return fmt.Errorf("address must be a string or a number, got %s", string(data))
}

// liquidctl statistic object as of v1.6.x.
type liquidctlStatistic struct {
	Bus         string        `json:"bus"`
	Address     deviceAddress `json:"address"`
	Description string        `json:"description"`
	Status      []status      `json:"status"`
}

// liquidctl status.
type status struct {
	Key   string      `json:"key"`
	Value interface{} `json:"value"` // liquidctl also send string metrics
	Unit  string      `json:"unit"`
}

// Metrics store per device ({deviceID: {metricID: prom.Gauge}})
var devices = map[string]map[string]*prometheus.GaugeVec{}

// path to liquidctl executable
var path string

func init() {
	p, ok := os.LookupEnv(envPath)
	if !ok {
		path = defaultLiquidCMD
	} else {
		path = p
	}
	log.Infof("liquidctl configured path, %s", path)

	// Register metrics available for each liquidctl device
	stats, err := liquidctl_stats()
	if err != nil {
		log.Warnf("Could not read liquidctl status: %v", err)
		return
	}
	for _, d := range stats {
		dname := deviceName(d.Address)
		devices[dname] = map[string]*prometheus.GaugeVec{}
		for _, m := range d.Status {
			name := metricName(m.Key, dname)

			// Register metrics based on type.
			switch t := m.Value.(type) {
			case float64:
				log.Infof("Registering metric '%s' for '%s' device", name, dname)
				devices[dname][name] = prometheus.NewGaugeVec(
					prometheus.GaugeOpts{
						Name: name,
						Help: fmt.Sprintf("%s %s (%s).", d.Description, m.Key, m.Unit),
					},
					[]string{"device"},
				)
				prometheus.MustRegister(devices[dname][name])
			default: // Currently only float64 are implemented
				log.Warnf("Registering metric '%s' for '%s' device failed since liquidctrl-exported does not yet support metrics of type '%T!'\n", name, dname, t)
			}
		}
	}
}

func main() {
	log.Info("Starting liquidctl exporter")

	port, ok := os.LookupEnv(envPort)
	if !ok {
		port = defaultPort
	}

	interval, ok := os.LookupEnv(envInterval)
	if !ok {
		interval = defaultInterval
	}
	i, _ := strconv.Atoi(interval)

	http.Handle("/metrics", promhttp.Handler())
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<html>
			<head><title>liquidctl Exporter</title></head>
			<body>
			<h1>liquidctl Exporter</h1>
			<p><a href="/metrics">Metrics</a></p>
			</body>
			</html>`))
	})
	log.Infof("Exposing mertics over HTTP on port: %s", port)
	go http.ListenAndServe(fmt.Sprintf(":%s", port), nil)

	// collection loop, without Desc/Collector pathern
	for {
		stats, err := liquidctl_stats()
		if err != nil {
			log.Fatal(err)
		}
		for _, d := range stats {
			dname := deviceName(d.Address)
			for _, m := range d.Status {
				name := metricName(m.Key, dname)

				// Push metric to db if it was registered
				_, ok := devices[dname][name]
				if ok {
					devices[dname][name].WithLabelValues(dname).Set(m.Value.(float64))
				}
			}
		}

		time.Sleep(time.Second * time.Duration(i))
	}
}

func liquidctl_stats() ([]liquidctlStatistic, error) {
	cmd := exec.Command(path, "status", "--json")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil, err
	}

	var stats []liquidctlStatistic
	if err := json.Unmarshal(out.Bytes(), &stats); err != nil {
		return nil, err
	}

	return stats, nil
}

func metricName(n, device string) string {
	// Format: metricPrefix_deviceID_metric
	// replace spaces with underscores
	name := strings.ReplaceAll(n, " ", "_")
	// trim + signes
	name = strings.Trim(strings.ToLower(name), "+")
	// Append common prefix for all metrics
	name = fmt.Sprintf("%s_%s", metricPrefix, name)
	// trimming dots by split+join
	return strings.Join(strings.Split(name, "."), "")
}

// returns Unix device as an identifier/name of a liquidctl managed device
func deviceName(n deviceAddress) string {
	s := string(n)
	if i := strings.Index(s, "/dev/"); i >= 0 {
		return s[i+len("/dev/"):]
	}
	return s
}
