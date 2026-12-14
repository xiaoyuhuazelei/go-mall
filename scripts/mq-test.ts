/**
 * 订单超时自动取消测试（RocketMQ 延迟消息 + 扫表兜底）
 *
 * 覆盖：
 *   1. 下单后库存被锁定（stock 减少、sales 不变）
 *   2. 超时后订单自动取消、库存恢复
 *   3. 取消后再次取消返回 409（状态 CAS 幂等）
 *   4. 已支付订单不会被超时消息误取消（sales 增加、库存不恢复）
 *
 * 准备：
 *   cd scripts
 *   npm install
 *
 * 运行（先确认 config/config.yaml 里 order.timeout 是 1m 再用默认参数）：
 *   npx ts-node --transpile-only mq-test.ts
 *   npm run mq-test
 *
 * 参数：
 *   --base-url  http://127.0.0.1:8080   服务地址
 *   --username  mqtester                测试账号
 *   --password  123456                  密码
 *   --expect    65                      预期取消耗时（秒），默认比 1m 档位多一点余量
 *   --max-wait  180                     最长等待（秒）
 *   --product-id 1                      指定商品，默认自动找库存 >= 2 的
 *   --skip-pay                          跳过「已支付不误取消」场景（省 70 秒）
 *
 * 说明：Node 14 没有全局 fetch，这里用 http/https 手写请求，零运行时依赖。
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
const USERNAME = argValue("username", "mqtester");
const PASSWORD = argValue("password", "123456");
const EXPECT = Number(argValue("expect", "65"));
const MAX_WAIT = Number(argValue("max-wait", "180"));
const PRODUCT_ID = Number(argValue("product-id", "0"));
const SKIP_PAY = argv.includes("--skip-pay");

const useColor = Boolean(process.stdout.isTTY);
const paint = (code: number, text: string): string => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const cyan = (text: string): string => paint(36, text);
const green = (text: string): string => paint(32, text);
const red = (text: string): string => paint(31, text);
const gray = (text: string): string => paint(90, text);
const yellow = (text: string): string => paint(33, text);

let checks = 0;
let failures = 0;

function step(title: string): void {
  console.log(`\n${cyan("==")} ${title}`);
}

function pass(text: string): void {
  console.log(`  ${green("PASS")}  ${text}`);
}

function fail(text: string, detail?: string): void {
  console.log(`  ${red("FAIL")}  ${text}`);
  if (detail) {
    console.log(`        ${gray(detail)}`);
  }
  failures += 1;
}

function info(text: string): void {
  console.log(`  ${gray(text)}`);
}

function check(condition: boolean, text: string, detail?: string): void {
  checks += 1;
  if (condition) {
    pass(text);
  } else {
    fail(text, detail);
  }
}

function dataOf(result: ApiResult): any {
  return result.body && result.body.data ? result.body.data : undefined;
}

function checkCode(result: ApiResult, status: number, code: number, text: string): void {
  checks += 1;
  const actualCode = result.body ? result.body.code : undefined;
  if (result.status === status && actualCode === code) {
    pass(`${text} [HTTP ${result.status} / code ${actualCode}]`);
    return;
  }
  fail(
    `${text} [期望 HTTP ${status} / code ${code}，实际 HTTP ${result.status} / code ${
      actualCode === undefined ? "-" : actualCode
    }]`,
    result.raw ? `响应: ${result.raw}` : undefined,
  );
}

// 手写 HTTP 请求：兼容 Node 14，自带 15s 超时
function api(
  method: string,
  path: string,
  options: { body?: unknown; token?: string } = {},
): Promise<ApiResult> {
  return new Promise<ApiResult>((resolve) => {
    let url: URL;
    try {
      url = new URL(`${BASE_URL}${path}`);
    } catch (error) {
      resolve({ status: 0, body: null, raw: `非法 URL: ${String(error)}`, headers: {} });
      return;
    }

    const isTls = url.protocol === "https:";
    const transport = isTls ? https : http;
    const payload = options.body === undefined ? null : Buffer.from(JSON.stringify(options.body), "utf8");

    const headers: Record<string, string | number> = {};
    if (payload) {
      headers["Content-Type"] = "application/json";
      headers["Content-Length"] = payload.length;
    }
    if (options.token) {
      headers["Authorization"] = `Bearer ${options.token}`;
    }

    const req = transport.request(
      {
        protocol: url.protocol,
        hostname: url.hostname,
        port: url.port || (isTls ? 443 : 80),
        path: `${url.pathname}${url.search}`,
        method,
        headers,
        timeout: 15000,
      },
      (res) => {
        const chunks: Buffer[] = [];
        res.on("data", (chunk: Buffer) => chunks.push(chunk));
        res.on("end", () => {
          const raw = Buffer.concat(chunks).toString("utf8");
          let body: any = null;
          try {
            body = raw ? JSON.parse(raw) : null;
          } catch (error) {
            body = null;
          }
          resolve({ status: res.statusCode || 0, body, raw, headers: res.headers });
        });
      },
    );

    req.on("timeout", () => req.destroy(new Error("请求超时")));
    req.on("error", (error) => {
      resolve({ status: 0, body: null, raw: String(error), headers: {} });
    });

    if (payload) {
      req.write(payload);
    }
    req.end();
  });
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

interface Snapshot {
  stock: number;
  sales: number;
}

async function snapshot(productId: number): Promise<Snapshot | undefined> {
  const result = await api("GET", `/api/v1/products/${productId}`);
  const data = dataOf(result);
  if (!data) {
    return undefined;
  }
  return { stock: Number(data.stock), sales: Number(data.sales) };
}

async function waitOrderStatus(
  token: string,
  orderId: number,
  want: number,
  maxSeconds: number,
): Promise<{ status: number; elapsed: number }> {
  const startedAt = Date.now();
  let status = -1;

  while ((Date.now() - startedAt) / 1000 < maxSeconds) {
    const result = await api("GET", `/api/v1/orders/${orderId}`, { token });
    const data = dataOf(result);
    if (data) {
      status = Number(data.status);
      if (status === want) {
        break;
      }
    }
    await sleep(2000);
  }

  return { status, elapsed: Math.round(((Date.now() - startedAt) / 1000) * 10) / 10 };
}

async function main(): Promise<void> {
  console.log(cyan("订单超时自动取消测试"));
  info(`服务: ${BASE_URL}  预期取消耗时: ${EXPECT}s  最长等待: ${MAX_WAIT}s`);
  info(`超时配置请与 config/config.yaml 的 order.timeout 保持一致（默认演示为 1m）`);

  // ------------------------------------------------------------ 0. 健康检查
  step("0. 健康检查");
  const health = await api("GET", "/healthz");
  if (health.status !== 200) {
    console.log(red("服务不可用，请先启动： go run ./cmd/api -config config/config.yaml"));
    info(`返回: ${health.raw}`);
    process.exit(2);
  }
  pass("服务已就绪");

  // ------------------------------------------------------------ 1. 注册 / 登录
  step(`1. 注册并登录 ${USERNAME}`);
  const register = await api("POST", "/api/v1/users", {
    body: { username: USERNAME, password: PASSWORD, nickname: "MQTEST" },
  });
  if (!(register.body && register.body.code === 20002)) {
    checkCode(register, 200, 0, "注册成功");
  } else {
    info("用户已存在，跳过注册");
  }

  const login = await api("POST", "/api/v1/auth/login", {
    body: { username: USERNAME, password: PASSWORD },
  });
  checkCode(login, 200, 0, "登录成功");
  const loginData = dataOf(login);
  const token: string | undefined = loginData ? loginData.token : undefined;
  check(Boolean(token), "拿到 token");
  if (!token) {
    console.log(red("没有 token，无法继续"));
    process.exit(1);
  }

  // ------------------------------------------------------------ 2. 选商品
  step("2. 选择有库存的商品");
  let productId = PRODUCT_ID;
  if (!productId) {
    const list = await api("GET", "/api/v1/products?page=1&size=50");
    const data = dataOf(list);
    const items: any[] = Array.isArray(data) ? data : data && Array.isArray(data.items) ? data.items : [];
    const candidate = items.find((item) => Number(item.status) === 1 && Number(item.stock) >= 3);
    if (candidate) {
      productId = Number(candidate.id);
    }
  }
  check(productId > 0, `选中商品 id=${productId}`, "没有库存 >= 3 的上架商品，请用 --product-id 指定");
  if (!productId) {
    process.exit(1);
  }

  // ------------------------------------------------------------ 3. 下单锁库存
  step("3. 下单：库存锁定、销量不变");
  await api("DELETE", "/api/v1/cart", { token });

  const cart = await api("POST", "/api/v1/cart/items", {
    token,
    body: { product_id: productId, quantity: 2 },
  });
  checkCode(cart, 200, 0, "加入购物车 2 件");
  const cartItemId = dataOf(cart) ? dataOf(cart).id : undefined;

  const before = await snapshot(productId);
  check(Boolean(before), "读取下单前快照");

  const created = await api("POST", "/api/v1/orders", {
    token,
    body: {
      cart_item_ids: [cartItemId],
      receiver_name: "张三",
      receiver_phone: "13800138000",
      receiver_address: "北京市朝阳区某某路 1 号",
    },
  });
  checkCode(created, 200, 0, "创建订单");
  const orderData = dataOf(created);
  const orderId: number = orderData ? Number(orderData.id) : 0;
  check(orderId > 0, `拿到订单 id=${orderId}`);
  check(Boolean(orderData) && Number(orderData.status) === 0, "订单初始状态为待支付");

  const locked = await snapshot(productId);
  check(Boolean(locked) && Boolean(before) && locked!.stock === before!.stock - 2, "可售库存减少 2", `实际 ${locked && locked.stock}`);
  check(Boolean(locked) && Boolean(before) && locked!.sales === before!.sales, "销量未变（支付才计入）", `实际 ${locked && locked.sales}`);

  // ------------------------------------------------------------ 4. 等待超时取消
  step(`4. 等待自动取消（预期约 ${EXPECT}s）`);
  const waitResult = await waitOrderStatus(token, orderId, 2, MAX_WAIT);
  check(waitResult.status === 2, "订单被自动取消（status=2）", `实际 status=${waitResult.status}`);
  check(
    waitResult.elapsed >= EXPECT * 0.7 && waitResult.elapsed <= MAX_WAIT,
    `取消耗时在合理区间（${waitResult.elapsed}s）`,
    `预期 ${Math.round(EXPECT * 0.7)}~${MAX_WAIT}s；过早说明延迟档位配小了，过晚说明 MQ 没投递且扫表很慢`,
  );
  info(`实际耗时 ${waitResult.elapsed}s（延迟消息档位 1m 时通常 60~70s）`);

  const restored = await snapshot(productId);
  check(Boolean(restored) && Boolean(before) && restored!.stock === before!.stock, "库存已恢复", `实际 ${restored && restored.stock}`);
  check(Boolean(restored) && Boolean(before) && restored!.sales === before!.sales, "销量仍为 0（取消不计销量）");

  // ------------------------------------------------------------ 5. 幂等
  step("5. 重复取消不会重复加库存");
  const cancelAgain = await api("POST", `/api/v1/orders/${orderId}/cancel`, { token });
  checkCode(cancelAgain, 409, 40006, "再次取消被拒绝");
  const afterRepeat = await snapshot(productId);
  check(Boolean(afterRepeat) && Boolean(before) && afterRepeat!.stock === before!.stock, "库存没有被重复加回");

  // ------------------------------------------------------------ 6. 已支付不误取消
  if (SKIP_PAY) {
    info("已跳过「支付后不被超时取消」场景（--skip-pay）");
  } else {
    step("6. 支付后不会被超时消息误取消");
    await api("DELETE", "/api/v1/cart", { token });

    const cart2 = await api("POST", "/api/v1/cart/items", {
      token,
      body: { product_id: productId, quantity: 1 },
    });
    const cartItemId2 = dataOf(cart2) ? dataOf(cart2).id : undefined;

    const before2 = await snapshot(productId);
    const created2 = await api("POST", "/api/v1/orders", {
      token,
      body: {
        cart_item_ids: [cartItemId2],
        receiver_name: "李四",
        receiver_phone: "13900139000",
        receiver_address: "上海市浦东新区某某路 2 号",
      },
    });
    const orderId2 = dataOf(created2) ? Number(dataOf(created2).id) : 0;
    checkCode(created2, 200, 0, "创建第二笔订单");

    const paid = await api("POST", `/api/v1/orders/${orderId2}/pay`, { token });
    checkCode(paid, 200, 0, "立即支付");

    // 等到超过超时时间，确认延迟消息没有把已支付订单取消
    const waitSeconds = EXPECT + 10;
    info(`等待 ${waitSeconds}s，确认超时消息不会改动已支付订单...`);
    await sleep(waitSeconds * 1000);

    const order2 = await api("GET", `/api/v1/orders/${orderId2}`, { token });
    const order2Data = dataOf(order2);
    check(Boolean(order2Data) && Number(order2Data.status) === 1, "订单仍为已支付（status=1）", `实际 ${order2Data && order2Data.status}`);

    const after2 = await snapshot(productId);
    check(Boolean(after2) && Boolean(before2) && after2!.stock === before2!.stock - 1, "可售库存保持已扣减", `实际 ${after2 && after2.stock}`);
    check(Boolean(after2) && Boolean(before2) && after2!.sales === before2!.sales + 1, "销量 +1（支付后确认）", `实际 ${after2 && after2.sales}`);
  }

  // ------------------------------------------------------------ 7. 汇总
  const conclusion = failures === 0 ? green("超时取消链路正常") : red(`${failures} 项断言失败`);
  console.log(`\n${cyan("===")} 检查 ${checks} 项，失败 ${failures} 项：${conclusion}`);

  if (failures > 0) {
    console.log(`
${yellow("排查建议")}
  - 订单一直不取消：确认 config.yaml 的 order.timeout 是 1m，且日志有「订单超时扫描已启动」
  - 日志出现「发送订单超时消息失败」：RocketMQ 没起来，当前走扫表兜底（仍应能取消，只是慢一点）
  - 取消时间远大于预期：检查 scan_interval / scan_interval_degraded 配置
  - 库存对不上：把商品 id 和订单 id 发出来，用 SQL 核对 stock / locked_stock / sales
`);
    process.exit(1);
  }
}

main().catch((error) => {
  console.log(red(`测试异常: ${String(error)}`));
  process.exit(1);
});
