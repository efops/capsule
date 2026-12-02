// The dashboard in a real browser: what a person does there, checked.
//
//   capsule dashboard -listen 127.0.0.1:7391 &          (on a host with telemetry of ten capsules, as test/farm.sh leaves)
//   chrome --headless=new --remote-debugging-port=9333 about:blank &
//   node test/dashboard.mjs "http://127.0.0.1:7391/?key=<the key it printed>"
//
// Needs Node 22 or later and Chrome; nothing is installed for it.
const [url] = process.argv.slice(2);
const list = await (await fetch("http://127.0.0.1:9333/json")).json();
const ws = new WebSocket(list.find(t => t.type === "page").webSocketDebuggerUrl);
await new Promise(r => ws.onopen = r);
let id = 0; const waiting = new Map(), errors = [];
ws.onmessage = m => { const d = JSON.parse(m.data); if (d.id && waiting.has(d.id)) { waiting.get(d.id)(d); waiting.delete(d.id); }
  if (d.method === "Runtime.exceptionThrown") errors.push(d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text);
  if (d.method === "Runtime.consoleAPICalled" && d.params.type === "error") errors.push(d.params.args.map(a => a.value).join(" ")); };
const send = (method, params = {}) => new Promise(r => { waiting.set(++id, r); ws.send(JSON.stringify({ id, method, params })); });
const js = async code => { const r = await send("Runtime.evaluate", { expression: code, awaitPromise: true, returnByValue: true }); if (r.result.exceptionDetails) throw new Error(r.result.exceptionDetails.exception.description); return r.result.result.value; };
const sleep = ms => new Promise(r => setTimeout(r, ms));
await send("Runtime.enable"); await send("Page.enable");
await send("Page.navigate", { url }); await sleep(2500);
let failed = 0; const check = (what, ok, got) => { console.log((ok ? "ok   " : "FAIL ") + what + (ok ? "" : " (got: " + JSON.stringify(got) + ")")); if (!ok) failed++; };

check("the key left the address", !(await js("location.href")).includes("key="), await js("location.href"));
check("the key cannot be read by the page's scripts", (await js("document.cookie")) === "", await js("document.cookie"));
const rows = await js("document.querySelectorAll('#capsules tbody tr').length");
check("the overview lists the capsules", rows === 10, rows);
check("no detail is open before a capsule is picked", await js("document.getElementById('detail').hidden"));
await js("[...document.querySelectorAll('#periods button')].find(b => b.textContent === '24 hours').click()"); await sleep(1500);
check("choosing a period marks it", await js("[...document.querySelectorAll('#periods button')].find(b => b.getAttribute('aria-pressed') === 'true').textContent") === "24 hours");
await js("[...document.querySelectorAll('#capsules tbody tr')].find(r => r.textContent.startsWith('db1')).click()"); await sleep(1500);
check("picking a capsule opens it", (await js("document.getElementById('detail-name').textContent")) === "db1");
check("the address remembers the view", (await js("location.hash")) === "#db1/86400", await js("location.hash"));
check("six charts are drawn", (await js("document.querySelectorAll('#charts .chart').length")) === 6);
const before = await js("document.querySelector('#charts .readout').textContent");
check("a chart says its latest value without being touched", /latest/.test(before) && /\d/.test(before), before);
// The pointer over the first chart: every chart follows.
const moved = await js(`(() => { const s = document.querySelector('#charts svg'), r = s.getBoundingClientRect();
  s.dispatchEvent(new PointerEvent('pointermove', { clientX: r.left + r.width * 0.25, clientY: r.top + 40, bubbles: true }));
  return [...document.querySelectorAll('#charts .chart')].map(c => ({ text: c.querySelector('.readout').textContent, hair: c.querySelector('.hair').getAttribute('visibility'), x: c.querySelector('.hair').getAttribute('x1') })); })()`);
check("the pointer shows a moment's values on every chart", moved.every(m => m.hair === "visible" && !/latest/.test(m.text) && m.x === moved[0].x), moved);
const x1 = moved[0].x;
await js("document.querySelector('#charts svg').dispatchEvent(new PointerEvent('pointerleave', {}))");
check("leaving the chart returns to the latest value", /latest/.test(await js("document.querySelector('#charts .readout').textContent")));
const keyed = await js(`(() => { const c = document.querySelectorAll('#charts .chart')[1]; c.focus();
  c.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true })); const a = c.querySelector('.hair').getAttribute('x1');
  c.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true })); const b = c.querySelector('.hair').getAttribute('x1');
  return { a: +a, b: +b, hair: c.querySelector('.hair').getAttribute('visibility') }; })()`);
check("arrow keys move along a chart", keyed.hair === "visible" && keyed.b < keyed.a, keyed);
await sleep(5500); // a refresh passes
check("a refresh keeps the place on the chart and the focus", (await js("document.activeElement.classList.contains('chart') && document.activeElement.querySelector('.hair').getAttribute('visibility')")) === "visible");
await js("document.getElementById('as-table').click()");
const table = await js("({ rows: document.querySelectorAll('#figures tbody tr').length, cols: document.querySelectorAll('#figures thead th').length, charts: document.getElementById('charts').hidden })");
check("the figures can be read as a table instead", table.rows > 20 && table.cols === 10 && table.charts, table);
await js("document.getElementById('as-table').click()");
check("starts and exits are listed", (await js("document.querySelectorAll('#events tbody tr').length")) > 1);
const badges = await js("[...document.querySelectorAll('.badge')].map(b => ({ text: b.textContent, shape: !!b.querySelector('svg') }))");
check("a note is a shape and words, not a colour alone", badges.length > 0 && badges.every(b => b.shape && b.text.length > 3), badges.slice(0, 2));
await js("document.getElementById('close').click()"); await sleep(300);
check("closing the capsule hides it and tidies the address", (await js("document.getElementById('detail').hidden && location.hash === ''")));
check("everything on the page came from the dashboard itself", (await js("performance.getEntriesByType('resource').every(e => e.name.startsWith(location.origin))")));
const wide = await js("document.documentElement.scrollWidth <= document.documentElement.clientWidth");
check("nothing sticks out sideways", wide);
check("no script error in all of that", errors.length === 0, errors);
ws.close(); process.exit(failed ? 1 : 0);
