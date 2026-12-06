// Prometheus, the monitoring system, as a capsule.
capsule: {
	name: "prometheus"
	command: ["/opt/prometheus-3.16.0.linux-amd64/prometheus",
		"--config.file=/etc/prometheus.yml", "--storage.tsdb.path=/data"]
	publish: [9090]                           // the only port that may be opened
	volumes: [{name: "data", path: "/data"}]  // everything else is read-only
	limits: {memory: "512M", cpus: 1, pids: 128}
}
rootfs: {
	from: "alpine-minirootfs-3.20.3-x86_64.tar.gz"
	add: [{from: "prometheus-3.16.0.linux-amd64.tar.gz", to: "/opt"}]
	files: "/etc/prometheus.yml": contents: """
		scrape_configs:
		  - job_name: prometheus
		    scrape_interval: 2s
		    static_configs: [{targets: ["localhost:9090"]}]

		"""
}
