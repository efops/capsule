// A language model answering over HTTP, computed on one of the host's GPUs.
// The model's files are part of what is sealed.
//   sh examples/build.sh gpu-llm dev.key
//   sudo capsule run -publish 127.0.0.1:8080:8080 examples/out/llm
//   curl -d 'What is a GPU?' http://127.0.0.1:8080/ask
capsule: {
	name: "llm"
	command: ["/opt/python/bin/python3", "/app/serve.py"]
	env: {
		PYTHONUNBUFFERED:        "1"
		PYTHONDONTWRITEBYTECODE: "1" // the root filesystem is read-only
		PYTHONPATH:              "/opt/site"
		HF_HUB_OFFLINE:          "1" // everything it needs is in the capsule
		HOME:                    "/tmp"
	}
	publish: [8080]
	gpus: count: 1
	limits: {memory: "16G", pids: 512}
}
rootfs: {
	from: "../.cache/glibc.tar.gz" // the driver's libraries need the GNU C library
	add: [
		{from: "../.cache/python-gnu.tar.gz", to: "/opt"}, // unpacks as /opt/python
		{from: "../.cache/gpu-site", to: "/opt/site"},     // PyTorch with its CUDA runtime, and transformers
		{from: "../.cache/model", to: "/model"},           // the model's weights and its tokenizer
	]
	files: "/app/serve.py": source: "serve.py"
}
