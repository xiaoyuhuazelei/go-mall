/**
 * 支付回调测试（TypeScript + ts-node，兼容 Node 14）
 *
 * 覆盖模拟支付网关回调：
 *   1. 验签：错误签名 / 过期时间戳 → 401 / 50001
 *   2. 金额校验：金额与订单不一致 → 400 / 50002，订单保持待支付
 *   3. 成功回调：订单待支付 → 已支付，库存锁定转销量
 *   4. 重复回调：同一报文再发一次 → 200 且不重复确认库存（幂等）
 *   5. 发货后延迟回调：订单已发货仍属于已支付 → 200 幂等
 *   6. 已取消订单收到支付成功 → 409 / 40006
 *   7. 未知订单号 → 404 / 40003
 *
 * 运行（需服务已启动、MySQL/Redis 容器在跑）：
 *   cd scripts
 *   npx ts-node --transpile-only pay-test.ts
 *   npx ts-node --transpile-only pay-test.ts --callback-secret mall-dev-pay-secret
 *
 * 签名方案：X-Pay-Timestamp + X-Pay-Signature = hex(HMAC-SHA256(secret, ts + "." + rawBody))
 */

import * as http from "http";
import * as https from "https";
import { URL } from "url";
import { createHmac } from "crypto";
import { execFileSync } from "child_process";

interface ApiResult {
  status: number;
  body: any;
  raw: string;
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
const CALLBACK_SECRET = argValue("callback-secret", "mall-dev-pay-secret");
const MYSQL_CONTAINER = argValue("mysql-container", "mall-mysql");
const MYSQL_USER = argValue("mysql-user", "root");
const MYSQL_PASSWORD = argValue("mysql-password", "123456");
const MYSQL_DB = argValue("mysql-db", "mall");

const useColor = Boolean(process.stdout.isTTY);
const paint = (code: number, text: string): string => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const green = (text: string): string => paint(32, text);
const red = (text: string): string => paint(31, text);
const gray = (text: string): string => paint(90, text);
const cyan = (text: string): string => paint(36, text);

let checks = 0;
let failures = 0;

function check(ok: boolean, name: string, detail = ""): void {
  checks += 1;
  if (ok) {
    console.log(`  ${green("PASS")}  ${name}`);
    return;
  }
  failures += 1;
  console.log(`  ${red("FAIL")}  ${name}${detail ? `\n        ${detail}` : ""}`);
}

function api(
  method: string,
  path: string,
  options: { token?: string; body?: any; rawBody?: string; headers?: Record<string, string> } = {},
): Promise<ApiResult> {
  const url = new URL(BASE_URL + path);
  const payload = options.rawBody !== undefined ? options.rawBody : options.body === undefined ? undefined : JSON.stringify(options.body);
  const headers: Record<string, string> = { "Content-Type": "application/json" };
  if (options.token) {
    headers.Authorization = `Bearer ${options.token}`;
  }
  Object.assign(headers, options.headers || {});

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
          resolve({ status: res.statusCode || 0, body, raw });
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

function checkCode(result: ApiResult, status: number, code: number, label: string): void {
  const ok = result.status === status && Boolean(result.body && result.body.code === code);
  check(ok, label, `want ${status}/${code}, got ${result.status}/${result.body ? result.body.code : "-"}: ${result.raw}`);
}

function dataOf(result: ApiResult): any {
  return result.body && result.body.data ? result.body.data : null;
}

function mustData(result: ApiResult, action: string): any {
  const data = dataOf(result);
  if (data === null) {
    throw new Error(`${action}失败: ${result.raw}`);
  }
  return data;
}

function grantAdmin(target: string): void {
  const sql = `UPDATE users SET role = 1 WHERE username = '${target}'`;
  try {
    execFileSync(
      "docker",
      ["exec", MYSQL_CONTAINER, "mysql", `-u${MYSQL_USER}`, `-p${MYSQL_PASSWORD}`, MYSQL_DB, "-e", sql],
      { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] },
    );
  } catch (error: any) {
    const stderr = error && error.stderr ? String(error.stderr) : String(error);
    throw new Error(`授予管理员失败（docker exec ${MYSQL_CONTAINER} mysql ...）: ${stderr.trim()}`);
  }
}

async function registerAndLogin(username: string): Promise<string> {
  const register = await api("POST", "/api/v1/users", {
    body: { username, password: PASSWORD, nickname: "PAYTEST" },
  });
  if (register.status !== 200 && !(register.body && register.body.code === 20002)) {
    throw new Error(`注册失败(${username}): ${register.raw}`);
  }
  const login = await api("POST", "/api/v1/auth/login", {
    body: { username, password: PASSWORD },
  });
  const data = dataOf(login);
  if (!data || !data.token) {
    throw new Error(`登录失败(${username}): ${login.raw}`);
  }
  return data.token as string;
}

function sign(timestamp: number, rawBody: string, secret = CALLBACK_SECRET): string {
  return createHmac("sha256", secret).update(`${timestamp}.${rawBody}`).digest("hex");
}

// 发送一次回调：返回响应；tamper=true 时故意改写报文但保留原签名
function callback(
  payload: { order_no: string; trade_no: string; amount: string; status: string },
  options: { timestamp?: number; secret?: string; tamper?: boolean } = {},
): Promise<ApiResult> {
  const rawBody = JSON.stringify(payload);
  const timestamp = options.timestamp ?? Math.floor(Date.now() / 1000);
  const sentBody = options.tamper ? rawBody.replace(/"amount":"[^"]*"/, `"amount":"${payload.amount}"`).replace("}", ',"extra":"x"}') : rawBody;
  return api("POST", "/api/v1/payments/callback", {
    rawBody: sentBody,
    headers: {
      "X-Pay-Timestamp": String(timestamp),
      "X-Pay-Signature": sign(timestamp, rawBody, options.secret),
    },
  });
}

async function main(): Promise<void> {
  const suffix = `${Date.now() % 1000000}`;
  const seller = `payseller${suffix}`;
  const buyer = `paybuyer${suffix}`;
  const stamp = new Date().toISOString().replace(/[-:TZ.]/g, "").slice(0, 14);

  console.log(cyan("支付回调测试"));

  // ---------------------------------------------------------------- 准备数据
  const health = await api("GET", "/healthz");
  if (health.status !== 200) {
    console.log(red("服务不可用，请先启动服务"));
    process.exit(2);
  }

  const sellerToken = await registerAndLogin(seller);
  grantAdmin(seller);
  const buyerToken = await registerAndLogin(buyer);

  const category = await api("POST", "/api/v1/categories", {
    token: sellerToken,
    body: { name: `PAY-CAT-${stamp}`, sort: 1 },
  });
  const categoryId = mustData(category, "创建分类").id;

  const product = await api("POST", "/api/v1/products", {
    token: sellerToken,
    body: {
      category_id: categoryId,
      name: `PAY-PRODUCT-${stamp}`,
      description: "pay callback test",
      price: "12.50",
      stock: 5,
    },
  });
  const productId = mustData(product, "创建商品").id;

  await api("PATCH", `/api/v1/products/${productId}/status`, {
    token: sellerToken,
    body: { status: 1 },
  });

  await createOrder(buyerToken, productId, stamp);
  const firstOrder = await getLatestOrder(buyerToken);
  const orderNo = firstOrder.order_no;
  const amount = firstOrder.total_amount;
  check(amount === "12.50", `订单金额 12.50，实际 ${amount}`);

  // ---------------------------------------------------------------- 1. 验签
  const basePayload = { order_no: orderNo, trade_no: `T-${stamp}`, amount, status: "SUCCESS" };

  const badSig = await callback(basePayload, { secret: "wrong-secret" });
  checkCode(badSig, 401, 50001, "错误签名被拒（401 / 50001）");

  const stale = await callback(basePayload, { timestamp: Math.floor(Date.now() / 1000) - 3600 });
  checkCode(stale, 401, 50001, "过期时间戳被拒（401 / 50001）");

  const tampered = await callback(basePayload, { tamper: true });
  checkCode(tampered, 401, 50001, "报文被篡改但沿用原签名被拒");

  const pendingAfterBad = await api("GET", `/api/v1/orders/${firstOrder.id}`, { token: buyerToken });
  check(Boolean(dataOf(pendingAfterBad)) && dataOf(pendingAfterBad).status === 0, "验签失败不改订单状态");

  // ---------------------------------------------------------------- 2. 金额校验
  const wrongAmount = await callback({ ...basePayload, amount: "0.01" });
  checkCode(wrongAmount, 400, 50002, "金额不一致被拒（400 / 50002）");

  const pendingAfterAmount = await api("GET", `/api/v1/orders/${firstOrder.id}`, { token: buyerToken });
  check(Boolean(dataOf(pendingAfterAmount)) && dataOf(pendingAfterAmount).status === 0, "金额不一致不改订单状态");

  // ---------------------------------------------------------------- 3. 成功回调
  const ok = await callback(basePayload);
  checkCode(ok, 200, 0, "合法回调成功");

  const paid = await api("GET", `/api/v1/orders/${firstOrder.id}`, { token: buyerToken });
  const paidData = dataOf(paid);
  check(Boolean(paidData) && paidData.status === 1, "订单状态变为已支付");
  check(Boolean(paidData) && Boolean(paidData.paid_at), "写入支付时间");

  const productAfterPay = await api("GET", `/api/v1/products/${productId}`);
  const stockAfterPay = Number(mustData(productAfterPay, "查询商品").stock);
  check(stockAfterPay === 4, `支付后可售库存不再变化（期望 4，实际 ${stockAfterPay}）`);

  // ---------------------------------------------------------------- 4. 重复回调
  const duplicate = await callback(basePayload);
  checkCode(duplicate, 200, 0, "重复回调仍返回成功（幂等）");

  const afterDup = await api("GET", `/api/v1/products/${productId}`);
  check(Number(mustData(afterDup, "查询商品").stock) === 4, "重复回调不重复扣/确认库存");

  // 发货后订单状态推进到 3，仍属于「已支付」，延迟/重试回调必须继续幂等成功
  const ship = await api("POST", `/api/v1/admin/orders/${firstOrder.id}/ship`, { token: sellerToken });
  checkCode(ship, 200, 0, "管理员发货（状态 1→3）");
  const lateCallback = await callback(basePayload);
  checkCode(lateCallback, 200, 0, "已发货订单的延迟回调仍幂等成功");

  // ---------------------------------------------------------------- 5. 未知订单 / 已取消订单
  const unknown = await callback({ ...basePayload, order_no: "no-such-order" });
  checkCode(unknown, 404, 40003, "未知订单号返回 404 / 40003");

  // 第二笔订单：下单后取消，再发支付成功回调
  await createOrder(buyerToken, productId, `${stamp}b`);
  const secondOrder = await getLatestOrder(buyerToken);
  await api("POST", `/api/v1/orders/${secondOrder.id}/cancel`, { token: buyerToken });
  const canceled = await callback({
    order_no: secondOrder.order_no,
    trade_no: `T2-${stamp}`,
    amount: secondOrder.total_amount,
    status: "SUCCESS",
  });
  checkCode(canceled, 409, 40006, "已取消订单收到支付回调返回 409 / 40006");

  // ---------------------------------------------------------------- 清理
  await api("DELETE", `/api/v1/products/${productId}`, { token: sellerToken });
  await api("DELETE", `/api/v1/categories/${categoryId}`, { token: sellerToken });

  console.log(`\n${cyan("===")} 检查 ${checks} 项，失败 ${failures} 项`);
  if (failures > 0) {
    console.log(gray("提示：--callback-secret 需与 config.yaml 的 payment.callback_secret 一致"));
  }
  process.exit(failures === 0 ? 0 : 1);
}

let lastOrderId = 0;

async function createOrder(buyerToken: string, productId: number, tag: string): Promise<void> {
  const cart = await api("POST", "/api/v1/cart/items", {
    token: buyerToken,
    body: { product_id: productId, quantity: 1 },
  });
  const itemId = mustData(cart, "加购").id;
  const order = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: {
      cart_item_ids: [itemId],
      receiver_name: "支付测试",
      receiver_phone: "13800000000",
      receiver_address: "测试地址",
      remark: tag,
    },
  });
  const data = mustData(order, "下单");
  lastOrderId = data.id;
}

async function getLatestOrder(buyerToken: string): Promise<any> {
  const detail = await api("GET", `/api/v1/orders/${lastOrderId}`, { token: buyerToken });
  return mustData(detail, "查询订单");
}

main().catch((error) => {
  console.log(red(`支付回调测试异常: ${String(error)}`));
  process.exit(2);
});
