// Captures screenshots and checks for horizontal overflow through a WebDriver
// endpoint (for example WebKitWebDriver --port=4444). It is intentionally
// optional: CI has no browser, developers can run it locally.
//
//   node scripts/visual-check.mjs http://127.0.0.1:8080 /tmp/hili-shots
import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";

const baseURL = (process.argv[2] ?? "http://127.0.0.1:8080").replace(/\/$/, "");
const outDir = process.argv[3] ?? "/tmp/hili-shots";
const driver = (process.env.WEBDRIVER_URL ?? "http://127.0.0.1:4444").replace(/\/$/, "");
const browser = process.env.WEBDRIVER_BROWSER ?? "MiniBrowser";
const viewports = [
  [1440, 1000],
  [1024, 768],
  [390, 844],
];
mkdirSync(outDir, { recursive: true });

async function wd(method, path, body) {
  const res = await fetch(driver + path, {
    method,
    headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${JSON.stringify(data)}`);
  return data.value;
}

const session = await wd("POST", "/session", {
  capabilities: { alwaysMatch: { browserName: browser } },
});
const sid = session.sessionId;
const q = (method, path, body) => wd(method, `/session/${sid}${path}`, body);
const js = (script) => q("POST", "/execute/sync", { script, args: [] });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

async function waitFor(expr, timeout = 25000) {
  const end = Date.now() + timeout;
  while (Date.now() < end) {
    try {
      if (await js(`return Boolean(${expr})`)) return true;
    } catch {
      // navigation in progress
    }
    await sleep(500);
  }
  return false;
}

const report = [];
try {
  const user = process.env.VISUAL_USER;
  const pass = process.env.VISUAL_PASS;
  if (user && pass) {
    await q("POST", "/url", { url: `${baseURL}/login` });
    await sleep(1200);
    const result = await q("POST", "/execute/async", {
      script: `const done=arguments[arguments.length-1];
        fetch('/api/auth/login',{method:'POST',headers:{'Content-Type':'application/json'},
          body:JSON.stringify({username:${JSON.stringify(user)},password:${JSON.stringify(pass)}})})
          .then(r=>r.json()).then(d=>{
            if(!d.token) return done('login failed');
            localStorage.setItem('hili.sessions.v1',JSON.stringify([d]));
            localStorage.setItem('hili.current_uid.v1',String(d.account.uid));
            localStorage.setItem('hili.profiles.v1',JSON.stringify({[d.account.uid]:d.default_profile_id}));
            done('ok');
          }).catch(e=>done(String(e)))`,
      args: [],
    });
    if (result !== "ok") throw new Error(`visual login: ${result}`);
  }

  const routes = [["home", "/"], ["watch", "/v/4"], ["space", "/u/1"], ["about", "/about"]];
  if (user && pass) routes.push(["me", "/me"], ["settings", "/settings"], ["messages", "/messages"]);

  for (const [width, height] of viewports) {
    await q("POST", "/window/rect", { width, height });
    await sleep(500);
    for (const [name, path] of routes) {
      await q("POST", "/url", { url: baseURL + path });
      await sleep(2500);
      await waitFor("!document.body.innerText.includes('正在读取')", 12000);
      await sleep(600);
      const metrics = await js(`return {
        path: location.pathname,
        scrollWidth: document.documentElement.scrollWidth,
        clientWidth: document.documentElement.clientWidth,
        title: document.title
      }`);
      metrics.overflow = metrics.scrollWidth > metrics.clientWidth + 1;
      metrics.viewport = `${width}x${height}`;
      metrics.route = name;
      report.push(metrics);
      const shot = await q("GET", "/screenshot");
      if (typeof shot === "string" && shot.length > 100) {
        writeFileSync(join(outDir, `${width}-${name}.png`), Buffer.from(shot, "base64"));
      }
    }
  }
} finally {
  await wd("DELETE", `/session/${sid}`).catch(() => undefined);
}

writeFileSync(join(outDir, "report.json"), JSON.stringify(report, null, 2));
const bad = report.filter((item) => item.overflow);
console.log(JSON.stringify(report, null, 2));
if (bad.length > 0) {
  console.error(`horizontal overflow on ${bad.length} page(s)`);
  process.exit(1);
}
