/**
 * 下单幂等键测试（TypeScript + ts-node，兼容 Node 14）
 *
 * 覆盖：
 *   1. 同一 Idempotency-Key 并发 10 次 → 只生成 1 笔订单，库存只减 1
 *   2. 同一 key 串行重放 → 返回同一 order_id，库存不再变化
 *   3. 非法 key（含空格等）→ 400
 *
 * 准备：
 *   cd scripts
 *   npm install
 *
 * 运行（需先执行 db-init 建表，服务已启动）：
 *   npx ts-node --transpile-only idem-test.ts
 */

import * as http from "http";
import * as https from "https";
import { URL } from "url";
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
const STOCK = Number(argValue("stock", "5"));
const MYSQL_CONTAINER = argValue("mysql-container", "mall-mysql");
const MYSQL_USER = argValue("mysql-user", "root");
const MYSQL_PASSWORD = argValue("mysql-password", "123456");
const MYSQL_DB = argValue("mysql-db", "mall");

// 建分类/商品需要管理员角色：测试脚本直接改库授予（生产由运维 Grant）。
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

function api(
  method: string,
  path: string,
  options: { token?: string; body?: any; headers?: Record<string, string> } = {},
): Promise<ApiResult> {
  const url = new URL(BASE_URL + path);
  const payload = options.body === undefined ? undefined : JSON.stringify(options.body);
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

function dataOf(result: ApiResult): any {
  return result.body && result.body.data ? result.body.data : null;
}

// mustData 用于「必须有 data」的前置步骤：失败时直接抛出原始响应，
// 避免后面出现 Cannot read property 'id' of null 这种没有信息量的报错。
function mustData<T>(result: ApiResult, action: string): T {
  const data = dataOf(result);
  if (data === null) {
    throw new Error(`${action}失败: ${result.raw}`);
  }
  return data as T;
}

async function login(username: string): Promise<string> {
  let result = await api("POST", "/api/v1/auth/login", { body: { username, password: PASSWORD } });
  if (!(result.status === 200 && result.body && result.body.code === 0)) {
    // 用户不存在就注册；注册失败要原样暴露，否则只会看到一个误导性的"密码错误"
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

async function stockOf(productId: number): Promise<number> {
  const result = await api("GET", `/api/v1/products/${productId}`);
  const data = dataOf(result);
  return data ? Number(data.stock) : -1;
}

async function main(): Promise<void> {
  // 用户名只允许字母数字（dto 上绑了 alphanum），不能用下划线
  const suffix = `${Date.now() % 1000000}`;
  const seller = `idemseller${suffix}`;

  console.log(cyan("下单幂等键测试"));

  const sellerToken = await login(seller);
  grantAdmin(seller);
  const buyer = `idembuyer${suffix}`;
  const buyerToken = await login(buyer);

  const category = await api("POST", "/api/v1/categories", {
    token: sellerToken,
    body: { name: `idem-cat-${suffix}`, sort: 1 },
  });
  const categoryId = mustData<{ id: number }>(category, "创建分类").id;

  const product = await api("POST", "/api/v1/products", {
    token: sellerToken,
    // price 是「元」的字符串，不是数字/分
    body: { category_id: categoryId, name: `idem-product-${suffix}`, price: "10.00", stock: STOCK },
  });
  const productId = mustData<{ id: number }>(product, "创建商品").id;

  await api("PATCH", `/api/v1/products/${productId}/status`, {
    token: sellerToken,
    body: { status: 1 },
  });

  const cart = await api("POST", "/api/v1/cart/items", {
    token: buyerToken,
    body: { product_id: productId, quantity: 1 },
  });
  const cartItemId = mustData<{ id: number }>(cart, "加入购物车").id;

  const body = {
    cart_item_ids: [cartItemId],
    receiver_name: "幂等测试",
    receiver_phone: "13800000000",
    receiver_address: "测试地址",
  };
  const key = `idem-${suffix}`;

  const before = await stockOf(productId);

  console.log(gray("\n== 1. 同一 key 并发 10 次"));
  const results = await Promise.all(
    Array.from({ length: 10 }, () =>
      api("POST", "/api/v1/orders", {
        token: buyerToken,
        body,
        headers: { "Idempotency-Key": key },
      }),
    ),
  );

  const okResults = results.filter((item) => item.status === 200 && item.body && item.body.code === 0);
  const inFlight = results.filter((item) => item.status === 409 && item.body && item.body.code === 40008);
  const orderIds = new Set(okResults.map((item) => dataOf(item).id));
  const after = await stockOf(productId);

  check("只产生一笔订单", orderIds.size === 1, `order ids=${[...orderIds].join(",")}`);
  check("其余请求返回 409/40008（处理中）", okResults.length + inFlight.length === 10,
    `200=${okResults.length} 409=${inFlight.length} 其它=${10 - okResults.length - inFlight.length}`);
  check("库存只减 1", before - after === 1, `before=${before} after=${after}`);

  console.log(gray("\n== 2. 同一 key 串行重放"));
  const replay = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body,
    headers: { "Idempotency-Key": key },
  });
  const replayData = dataOf(replay);
  const again = await stockOf(productId);

  check("重放返回 200", replay.status === 200 && replay.body && replay.body.code === 0, replay.raw);
  check("重放返回同一订单", replayData && [...orderIds][0] === replayData.id,
    `first=${[...orderIds][0]} replay=${replayData && replayData.id}`);
  check("重放不再扣库存", again === after, `after=${after} replay=${again}`);

  console.log(gray("\n== 3. 非法幂等键"));
  const invalid = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body,
    headers: { "Idempotency-Key": "bad key!" },
  });
  check("含非法字符返回 400", invalid.status === 400, invalid.raw);

  // 清理：取消订单回补库存，再删商品与分类
  console.log(gray("\n清理测试数据..."));
  for (const id of orderIds) {
    await api("POST", `/api/v1/orders/${id}/cancel`, { token: buyerToken });
  }
  const delProduct = await api("DELETE", `/api/v1/products/${productId}`, { token: sellerToken });
  if (!(delProduct.status === 200 && delProduct.body && delProduct.body.code === 0)) {
    console.log(yellow(`  删除商品失败，保留数据: ${delProduct.raw}`));
  }
  await api("DELETE", `/api/v1/categories/${categoryId}`, { token: sellerToken });

  console.log(`\n${cyan("===")} 检查 ${checks} 项，失败 ${failures} 项`);
  process.exit(failures === 0 ? 0 : 1);
}

main().catch((error) => {
  console.log(red(`幂等测试异常: ${String(error)}`));
  process.exit(2);
});
