// The demo on capsule's page: this dashboard answers from a recording, not
// from a host. What the page asks is looked up in telemetry.json, recorded
// from a farm of capsules, and its times are moved to now.
(function () {
  const recording = fetch("telemetry.json").then(r => r.json());
  const times = new Set(["now", "since", "last", "from", "t"]);
  function move(v, by, key) {
    if (typeof v === "number") return times.has(key) ? v + by : v;
    if (Array.isArray(v)) return key === "events" ? v.map(x => move(x, by)) : v;
    if (v && typeof v === "object") { const o = {}; for (const k in v) o[k] = move(v[k], by, k); return o; }
    return v;
  }
  window.fetch = async function (url) {
    const r = await recording;
    const answer = r.answers[url];
    if (!answer) return new Response("the recording has no answer to " + url, { status: 404 });
    return new Response(JSON.stringify(move(answer, Math.floor(Date.now() / 1000) - r.at)), { headers: { "Content-Type": "application/json" } });
  };
  addEventListener("DOMContentLoaded", function () {
    const note = document.createElement("p");
    note.style.cssText = "margin:0;padding:8px 16px;font:14px/1.4 system-ui,sans-serif;background:#fff1e6;color:#7c2d12;text-align:center";
    note.innerHTML = 'A recording: ten capsules on a test host, with faults injected, and one, llm, on a host with a GPU. This is the page <code>capsule dashboard</code> serves, unchanged. <a href="./" style="color:inherit">Back to the demos</a>';
    document.body.prepend(note);
  });
})();
