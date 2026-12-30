// A tool for an agent: Python that runs the program it is given on its standard
// input, in a workspace it keeps, with no network and for ten seconds at most.
//   sh examples/build.sh agent-tool dev.key
//   python3 examples/agent-tool/agent.py -trust dev.pub examples/out/tool
capsule: {
	name: "tool"
	command: ["/bin/sh", "-c", "cd /workspace && exec /opt/python/bin/python3 -"]
	env: {
		PYTHONDONTWRITEBYTECODE: "1" // the root filesystem is read-only
		PYTHONUNBUFFERED:        "1"
		HOME:                    "/workspace"
	}
	volumes: [{name: "workspace", path: "/workspace"}] // the one place it can write that is kept
	limits: {memory: "256M", cpus: 1, pids: 64, time: "10s"}
}
rootfs: {
	from: "../.cache/alpine.tar.gz"
	add: [{from: "../.cache/python.tar.gz", to: "/opt"}]
}
