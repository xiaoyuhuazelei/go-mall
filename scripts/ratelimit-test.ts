/**
 * 接口限流测试（TypeScript + ts-node，兼容 Node 14）
 *
 * 覆盖：
 *   1. 登录：前 burst 次放行，之后 429 / 10005
 *   2. 429 响应带 Retry-After 与 X-RateLimit-Remaining
 *   3. 下单：按用户限流，前 burst 次放行，之后 429
 *   4. 另一个用户不受影响（限流按用户而不是全局）
 *
 * 前置：服务已启动且 ratelimit.enabled=true；参数需与 config/config.yaml 一致。
 *
 * 运行：
 *   cd scripts
 *   npx ts-node --transpile-only ratelimit-test.ts
 *   npx ts-node --transpile-only ratelimit-test.ts --login-burst 10 --order-burst 50
 */

import * as http from "http";
import * as https from "https";
import { URL } from "url";

interface ApiResult {
  status: number;
  body: any;
  raw: string;
  headers: Record<string, string | string[] | undefined>;
}

const argv = process.argv.slice(2);

function argValue(name: string, fallback: string): string {
  const index = argv.indexOf(`--${name}`);
  if (index !== -1 && argv[index + 1]) {
    return argv[index + 1];
  }
  const inline = argv.find((item) => item.startsWith(`--${name}=`));
  return inline ? inline.slice(name.length + 3) : fallback;
}

const BASE_URL = argValue("base-url", "http://127.0.0.1:8080").replace(/\/+$/, "");
const PASSWORD = argValue("password", "123456");
const LOGIN_BURST = Number(argValue("login-burst", "10"));
const LOGIN_RATE = Number(argValue("login-rate", "5"));
const ORDER_BURST = Number(argValue("order-burst", "50"));
const ORDER_RATE = Number(argValue("order-rate", "20"));

const useColor = Boolean(process.stdout.isTTY);
const paint = (code: number, text: string): string => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const green = (text: string): string => paint(32, text);
const red = (text: string): string => paint(31, text);
const gray = (text: string): string => paint(90, text);
const cyan = (text: string): string => paint(36, text);
const yellow = (text: string): string => paint(33, text);

let checks = 0;
let failures = 0;

function check(name: string, ok: boolean, detail = ""): void {
  checks += 1;
  if (ok) {
    console.log(`  ${green("PASS")}  ${name}`);
    return;
  }
  failures += 1;
  console.log(`  ${red("FAIL")}  ${name}${detail ? `\n        ${detail}` : ""}`);
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function api(
  method: string,
  path: string,
  options: { token?: string; body?: any } = {},
): Promise<ApiResult> {
  const url = new URL(BASE_URL + path);
  const payload = options.body === undefined ? undefined : JSON.stringify(options.body);
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`;
  }

  return new Promise((resolve, reject) => {
    const client = url.protocol === "https:" ? https : http;
    const req = client.request(
      {
        method,
        hostname: url.hostname,
        port: url.port,
        path: url.pathname + url.search,
        headers,
      },
      (res) => {
        const chunks: Buffer[] = [];
        res.on("data", (chunk: Buffer) => chunks.push(chunk));
        res.on("end", () => {
          const raw = Buffer.concat(chunks).toString("utf8");
          let body: any = null;
          try {
            body = raw ? JSON.parse(raw) : null;
          } catch {
            body = null;
          }
          resolve({ status: res.statusCode || 0, body, raw, headers: res.headers });
        });
      },
    );
    req.on("error", reject);
    if (payload !== undefined) {
      req.write(payload);
    }
    req.end();
  });
}

function headerOf(result: ApiResult, name: string): string {
  const value = result.headers[name.toLowerCase()];
  if (Array.isArray(value)) {
    return value[0] || "";
  }
  return value || "";
}

function isLimited(result: ApiResult): boolean {
  return result.status === 429 || (result.body && result.body.code === 10005);
}

function dataOf(result: ApiResult): any {
  return result.body && result.body.data ? result.body.data : null;
}

async function login(username: string): Promise<string> {
  let result = await api("POST", "/api/v1/auth/login", { body: { username, password: PASSWORD } });
  if (!(result.status === 200 && result.body && result.body.code === 0)) {
    const register = await api("POST", "/api/v1/users", {
      body: { username, password: PASSWORD, nickname: username },
    });
    if (!(register.status === 200 && register.body && register.body.code === 0)) {
      throw new Error(`注册失败(${username}): ${register.raw}`);
    }
    result = await api("POST", "/api/v1/auth/login", { body: { username, password: PASSWORD } });
  }
  const data = dataOf(result);
  if (!data || !data.token) {
    throw new Error(`登录失败(${username}): ${result.raw}`);
  }
  return data.token as string;
}

// 等桶回满：burst / rate 秒后必然满，再加 1.5s 余量
async function waitRefill(burst: number, rate: number): Promise<void> {
  const seconds = burst / rate + 1.5;
  console.log(gray(`  等待令牌桶回满（${seconds.toFixed(1)}s）...`));
  await sleep(seconds * 1000);
}

async function main(): Promise<void> {
  const suffix = `${Date.now() % 1000000}`;
  console.log(cyan(`限流测试  base=${BASE_URL}  login=${LOGIN_RATE}/s burst=${LOGIN_BURST}  order=${ORDER_RATE}/s burst=${ORDER_BURST}`));

  // 登录接口按 IP 限流，先等桶回满，避免手动测试残留把这里打成 429
  await waitRefill(LOGIN_BURST, LOGIN_RATE);

  const userA = `rluserA${suffix}`;
  const userB = `rluserB${suffix}`;
  const tokenA = await login(userA);
  const tokenB = await login(userB);

  // ---------------------------------------------------------------- 1. 登录按 IP
  console.log(gray("\n== 1. 登录限流（按 IP）"));
  await waitRefill(LOGIN_BURST, LOGIN_RATE);

  const loginResults: ApiResult[] = [];
  for (let i = 0; i < LOGIN_BURST + 3; i += 1) {
    // 密码长度合法（>=6）但账号不存在：期望 401，不期望 400
    loginResults.push(await api("POST", "/api/v1/auth/login", {
      body: { username: "ratelimit_nobody", password: "wrongpass" },
    }));
  }

  const firstBlockedIndex = loginResults.findIndex(isLimited);
  const allowedBeforeBlock = firstBlockedIndex === -1 ? loginResults.length : firstBlockedIndex;

  check(`前 ${LOGIN_BURST} 次未被限流`, allowedBeforeBlock >= LOGIN_BURST,
    `实际放行 ${allowedBeforeBlock} 次（检查 login_burst 配置与服务是否重启）`);
  check("之后出现 429", firstBlockedIndex !== -1, "整轮都没被限流：确认 ratelimit.enabled=true 且已重启");
  if (firstBlockedIndex !== -1) {
    const blocked = loginResults[firstBlockedIndex];
    check("429 响应码为 10005", Boolean(blocked.body && blocked.body.code === 10005), blocked.raw);
    check("429 带 Retry-After", headerOf(blocked, "retry-after") !== "", JSON.stringify(blocked.headers));

    const firstAllowed = loginResults[0];
    const remaining = headerOf(firstAllowed, "x-ratelimit-remaining");
    check("放行响应带 X-RateLimit-Remaining 且等于 burst-1",
      remaining === String(LOGIN_BURST - 1),
      `remaining=${remaining} want=${LOGIN_BURST - 1}`);
  }

  // ---------------------------------------------------------------- 2. 下单按用户
  console.log(gray("\n== 2. 下单限流（按用户）"));
  await waitRefill(ORDER_BURST, ORDER_RATE);

  const orderBody = {
    cart_item_ids: [999999],
    receiver_name: "限流测试",
    receiver_phone: "13800000000",
    receiver_address: "测试地址",
  };

  // 空购物车必然业务失败（400），但请求已经过限流器，足够验证计数。
  // 必须并发发起：串行请求如果比补充速度还慢，永远触发不了 429。
  const total = ORDER_BURST + 30;
  const orderResults = await Promise.all(
    Array.from({ length: total }, () => api("POST", "/api/v1/orders", { token: tokenA, body: orderBody })),
  );
  const orderLimited = orderResults.filter(isLimited).length;
  const orderAllowed = orderResults.length - orderLimited;

  check(`用户 A 至少放行 ${ORDER_BURST} 次`, orderAllowed >= ORDER_BURST,
    `放行 ${orderAllowed} 次 / 共 ${total}（检查 order_burst 配置）`);
  check("用户 A 并发突刺后出现 429", orderLimited > 0,
    "全部放行：确认 order_rate 没有大到和请求速度相当");

  // 用户 B 不受用户 A 影响
  const other = await api("POST", "/api/v1/orders", { token: tokenB, body: orderBody });
  check("用户 B 不受用户 A 限流影响", !isLimited(other), `status=${other.status} ${other.raw}`);

  console.log(`\n${cyan("===")} 检查 ${checks} 项，失败 ${failures} 项`);
  if (failures > 0) {
    console.log(yellow("提示：参数需与 config/config.yaml 一致；改配置后要重启服务"));
  }
  process.exit(failures === 0 ? 0 : 1);
}

main().catch((error) => {
  console.log(red(`限流测试异常: ${String(error)}`));
  process.exit(2);
});
