// Linux x86-64, local Docker. The second device is a separate container, not
// another tab or a VM. It shares the kernel and read-only runtime files, never
// the workspace, browser profile, credentials or host network namespace.
import { execFile, spawn } from "node:child_process";
import { once } from "node:events";
import { existsSync, readFileSync, readlinkSync, realpathSync } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import { createConnection, createServer } from "node:net";
import { networkInterfaces } from "node:os";
import { basename, dirname, join } from "node:path";
import { createInterface } from "node:readline";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

function bridge(a, b) {
  const close = () => { a.destroy(); b.destroy(); };
  for (const s of [a, b]) s.on("error", close).on("close", close);
  a.pipe(b).pipe(a);
}

async function listen(address, accept) {
  const server = createServer(accept);
  server.listen(address);
  await once(server, "listening");
  return server;
}

const loopback = port => ({host: "127.0.0.1", port});
const namespace = name => readlinkSync("/proc/self/ns/" + name);

// Run as the unprivileged entrypoint. Application origins stay unchanged:
// guest loopback connects to two specific Unix sockets, not a general proxy.
async function guest() {
  const cg = f => { try { return readFileSync("/sys/fs/cgroup/" + f, "utf8").trim().replace(/\n/g, " "); } catch (e) { return e.code; } };
  let seen = "";
  setInterval(() => { const now = "pids peak=" + cg("pids.peak") + " events=" + cg("pids.events"); if (now !== seen) { seen = now; console.error("PROBE current=" + cg("pids.current") + " " + now); } }, 200);
  process.stdin.on("end", () => process.exit(0)).resume();
  for (const port of process.argv.slice(3)) {
    await listen(loopback(Number(port)), socket => bridge(socket, createConnection("/links/" + port)));
  }
  const chrome = spawn(process.argv[2], [
    "--headless", "--no-sandbox", "--disable-dev-shm-usage", "--disable-gpu",
    "--disable-background-networking", "--no-first-run", "--no-default-browser-check",
    "--user-data-dir=/tmp/profile", "--remote-debugging-port=0", "about:blank",
  ], {stdio: ["ignore", "ignore", "pipe"]});
  chrome.on("exit", code => process.exit(code || 1));
  for await (const line of createInterface({input: chrome.stderr})) {
    if (!line.startsWith("DevTools listening on ")) continue;
    const url = new URL(line.slice("DevTools listening on ".length));
    // Exactly one connection back to the CDP client. No published Docker ports.
    bridge(createConnection("/links/cdp"), createConnection(loopback(Number(url.port))));
    const ip = Object.values(networkInterfaces()).flat().find(a => !a.internal && a.family === "IPv4")?.address;
    console.log(JSON.stringify({path: url.pathname, ip, net: namespace("net"), pid: namespace("pid")}));
  }
}

if (process.argv[1] === "/guest.mjs") await guest();

const docker = (...args) => promisify(execFile)("docker", args, {timeout: 30000});
const mount = (source, target = source) => ["--mount", "type=bind,readonly,source=" + source + ",target=" + target];

// A Docker-internal bridge with no gateway separates the device from the
// host, the internet and the other containers. Ports are numeric and local.
export async function launchDevice({ ports, chromium }) {
  ports = [...new Set(ports.map(Number))];
  if (!ports.length || ports.some(port => !Number.isInteger(port) || port < 1024 || port > 65535)) {
    throw Error("expected unprivileged loopback service ports");
  }
  const binary = realpathSync(process.env.TEI_BROWSER_BINARY);
  const root = dirname(binary);
  const browserFile = existsSync(join(root, "chrome")) ? "chrome" : basename(binary);
  if (!["chrome-headless-shell", "headless_shell", "chrome"].includes(browserFile) || root === "/usr/bin") {
    throw Error("expected a dedicated Chromium runtime directory");
  }
  const links = await mkdtemp("/tmp/tei-device-");
  const name = basename(links).toLowerCase();
  const servers = [];
  let child, browser, network, stopped;
  const close = async () => {
    if (stopped) return;
    stopped = true;
    for (const server of servers) server.close();
    if (browser) await browser.close().catch(() => {});
    if (child) {
      child.stdin.end();
      if (child.exitCode === null) await docker("rm", "-f", name).catch(() => {});
    }
    if (network) await docker("network", "rm", network);
    await rm(links, {recursive: true, force: true});
  };
  try {
    for (const port of ports) {
      servers.push(await listen(join(links, String(port)), socket => bridge(socket, createConnection(loopback(port)))));
    }
    const cdp = await listen(join(links, "cdp"));
    servers.push(cdp);
    const connected = once(cdp, "connection");
    network = (await docker("network", "create", "--internal",
      "--opt", "com.docker.network.bridge.gateway_mode_ipv4=isolated", name)).stdout.trim();
    child = spawn("docker", [
      "run", "--pull=never", "--rm", "-i", "--init", "--name", name,
      "--network", name, "--read-only", "--cap-drop=ALL", "--security-opt=no-new-privileges",
      "--user", process.getuid() + ":" + process.getgid(), "--pids-limit=1024",
      "--tmpfs", "/tmp:rw,nosuid,nodev,size=384m,mode=1777", "--env", "HOME=/tmp",
      ...mount(links, "/links"), ...mount(fileURLToPath(import.meta.url), "/guest.mjs"),
      ...mount(process.execPath, "/node"), ...mount(root, "/chromium"),
      ...mount("/lib/x86_64-linux-gnu"), ...mount("/lib64"), ...mount("/etc/fonts"), ...mount("/usr/share/fonts"),
      "--entrypoint", "/node", "postgres:17.12-alpine", "/guest.mjs", "/chromium/" + browserFile, ...ports.map(String),
    ], {stdio: ["pipe", "pipe", "inherit"]});
    let timer;
    const [[line], [socket]] = await Promise.race([
      Promise.all([once(createInterface({input: child.stdout}), "line"), connected]),
      once(child, "exit").then(([code]) => { throw Error("device exited before CDP: " + code); }),
      new Promise((_, reject) => { timer = setTimeout(() => reject(Error("device CDP timeout")), 25000); }),
    ]).finally(() => clearTimeout(timer));
    const info = JSON.parse(line);
    if (!info.ip || info.pid === namespace("pid") || info.net === namespace("net")) {
      throw Error("missing independent device network or PID namespace");
    }
    const proxy = await listen(loopback(0), client => {
      proxy.close();
      bridge(client, socket);
    });
    servers.push(proxy);
    browser = await chromium.connectOverCDP("ws://127.0.0.1:" + proxy.address().port + info.path, {timeout: 15000});
    console.error("isolated device: Chromium %s, IP %s, %s, %s", browser.version(), info.ip, info.net, info.pid);
    return {browser, close, ip: info.ip};
  } catch (error) {
    await close();
    throw error;
  }
}
