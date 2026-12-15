/**
 * 并发下单压测：验证「原子扣库存」确实能防超卖（TypeScript + ts-node，兼容 Node 14）
 *
 * 准备：
 *   cd scripts
 *   npm install
 *
 * 运行：
 *   npx ts-node --transpile-only load.ts --concurrency 10 --stock 5
 *   npm run load
 *
 * 参数：
 *   --base-url     http://127.0.0.1:8080
 *   --concurrency  并发用户数，默认 10
 *   --stock        商品初始库存，默认 5
 *   --password     测试账号密码，默认 123456
 *
 * 流程：建分类 → 建商品(库存 S) → 上架 → 注册 N 个用户并各自加购 1 件
 *       → N 个请求同时下单 → 断言「成功数 = min(N, S) 且库存不为负」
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
const CONCURRENCY = Number(argValue("concurrency", "10"));
const STOCK = Number(argValue("stock", "5"));
const PASSWORD = argValue("password", "123456");
const MYSQL_CONTAINER = argValue("mysql-container", "mall-mysql");
const MYSQL_USER = argValue("mysql-user", "root");
const MYSQL_PASSWORD = argValue("mysql-password", "123456");
const MYSQL_DB = argValue("mysql-db", "mall");

// 建分类/商品需要管理员角色：压测脚本直接改库授予（生产由运维 Grant）。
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

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

const useColor = Boolean(process.stdout.isTTY);
const paint = (code: number, text: string): string => (useColor ? `\x1b[${code}m${text}\x1b[0m` : text);
const cyan = (text: string): string => paint(36, text);
const green = (text: string): string => paint(32, text);
const red = (text: string): string => paint(31, text);
const gray = (text: string): string => paint(90, text);
const yellow = (text: string): string => paint(33, text);

function dataOf(result: ApiResult): any {
  return result.body && result.body.data ? result.body.data : undefined;
}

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
      resolve({ status: 0, body: null, raw: `非法 URL: ${String(error)}` });
      return;
    }

    const isTls = url.protocol === "https:";
    const transport = isTls ? https : http;
    const payload = options.body === undefined ? null : Buffer.from(JSON.stringify(options.body), "utf8");

    const headers: Record<string, string | number> = {};
    if (options.token) {
      headers.Authorization = `Bearer ${options.token}`;
    }
    if (payload) {
      headers["Content-Type"] = "application/json";
      headers["Content-Length"] = payload.length;
    }

    const request = transport.request(
      {
        protocol: url.protocol,
        hostname: url.hostname,
        port: url.port || (isTls ? 443 : 80),
        path: `${url.pathname}${url.search}`,
        method,
        headers,
        timeout: 30000,
      },
      (response) => {
        const chunks: Buffer[] = [];
        response.on("data", (chunk: Buffer) => chunks.push(chunk));
        response.on("end", () => {
          const raw = Buffer.concat(chunks).toString("utf8");
          let body: any = null;
          if (raw) {
            try {
              body = JSON.parse(raw);
            } catch {
              body = null;
            }
          }
          resolve({ status: response.statusCode || 0, body, raw });
        });
      },
    );

    request.on("timeout", () => request.destroy(new Error("请求超时（30s）")));
    request.on("error", (error: Error) => resolve({ status: 0, body: null, raw: String(error) }));

    if (payload) {
      request.write(payload);
    }
    request.end();
  });
}

async function registerAndLogin(username: string): Promise<string> {
  let register: ApiResult | undefined;
  // 注册按 IP 限流：压测要连续初始化 N 个账号，遇到 429 等令牌补充后重试
  for (let attempt = 0; attempt < 60; attempt += 1) {
    register = await api("POST", "/api/v1/users", {
      body: { username, password: PASSWORD, nickname: "LOAD" },
    });
    if (register.status !== 429) {
      break;
    }
    await sleep(200);
  }
  if (!register || (register.status !== 200 && !(register.body && register.body.code === 20002))) {
    throw new Error(`注册失败 ${username}: ${register ? register.raw : "无响应"}`);
  }

  const login = await api("POST", "/api/v1/auth/login", {
    body: { username, password: PASSWORD },
  });
  const data = dataOf(login);
  if (!data || !data.token) {
    throw new Error(`登录失败 ${username}: ${login.raw}`);
  }
  return data.token;
}

async function main(): Promise<void> {
  if (CONCURRENCY < 1 || STOCK < 1) {
    console.error(red("--concurrency 和 --stock 都必须 >= 1"));
    process.exit(2);
  }

  console.log(cyan("== 并发下单压测"));
  console.log(`   并发用户: ${CONCURRENCY}`);
  console.log(`   初始库存: ${STOCK}`);

  const health = await api("GET", "/healthz");
  if (health.status !== 200) {
    console.log(red("服务不可用，请先启动： go run ./cmd/api -config config/config.yaml"));
    process.exit(2);
  }

  const stamp = new Date()
    .toISOString()
    .replace(/[-:TZ.]/g, "")
    .slice(0, 14);
  const categoryName = `LOAD-CAT-${stamp}`;
  const productName = `LOAD-${stamp}`;

  // 卖家：建分类与商品
  console.log(gray("\n准备数据：卖家账号 → 分类 → 商品 → 上架"));
  const sellerUsername = `load${stamp}s`;
  const sellerToken = await registerAndLogin(sellerUsername);
  grantAdmin(sellerUsername);

  const category = await api("POST", "/api/v1/categories", {
    token: sellerToken,
    body: { name: categoryName, sort: 1 },
  });
  const categoryData = dataOf(category);
  const categoryId = categoryData ? categoryData.id : undefined;

  const product = await api("POST", "/api/v1/products", {
    token: sellerToken,
    body: {
      category_id: categoryId,
      name: productName,
      description: "concurrency test",
      price: "1.00",
      stock: STOCK,
    },
  });
  const productData = dataOf(product);
  const productId = productData ? productData.id : undefined;

  const publish = await api("PATCH", `/api/v1/products/${productId}/status`, {
    token: sellerToken,
    body: { status: 1 },
  });
  if (publish.status !== 200) {
    console.error(red(`上架失败: ${publish.raw}`));
    process.exit(1);
  }

  // 买家：N 个用户各自加购 1 件
  console.log(gray(`注册 ${CONCURRENCY} 个买家并加购...`));
  const buyers: Array<{ token: string; cartItemId: number }> = [];
  for (let i = 0; i < CONCURRENCY; i += 1) {
    const token = await registerAndLogin(`load${stamp}b${i}`);
    const cart = await api("POST", "/api/v1/cart/items", {
      token,
      body: { product_id: productId, quantity: 1 },
    });
    const cartData = dataOf(cart);
    if (!cartData || !cartData.id) {
      console.error(red(`加购失败（第 ${i + 1} 个买家）: ${cart.raw}`));
      process.exit(1);
    }
    buyers.push({ token, cartItemId: cartData.id });
    process.stdout.write(".");
  }
  process.stdout.write("\n");

  // 同时下单
  console.log(gray(`\n${CONCURRENCY} 个请求同时下单...`));
  const startedAt = Date.now();
  const results = await Promise.all(
    buyers.map((buyer) =>
      api("POST", "/api/v1/orders", {
        token: buyer.token,
        body: {
          cart_item_ids: [buyer.cartItemId],
          receiver_name: "压测",
          receiver_phone: "13800138000",
          receiver_address: "压测地址",
        },
      }),
    ),
  );
  const elapsed = Date.now() - startedAt;

  let success = 0;
  let notEnough = 0;
  const others: ApiResult[] = [];
  // 记录下单成功的订单与「买家自己的 token」：取消接口校验归属，卖家 token 会 404
  const successOrders: Array<{ orderId: number; token: string }> = [];

  for (let i = 0; i < results.length; i += 1) {
    const result = results[i];
    const code = result.body ? result.body.code : undefined;
    if (result.status === 200 && code === 0) {
      success += 1;
      const data = dataOf(result);
      if (data && data.id) {
        successOrders.push({ orderId: data.id, token: buyers[i].token });
      }
    } else if (code === 40004) {
      notEnough += 1;
    } else {
      others.push(result);
    }
  }

  const finalProduct = await api("GET", `/api/v1/products/${productId}`);
  const finalProductData = dataOf(finalProduct);
  const finalStock = finalProductData ? Number(finalProductData.stock) : NaN;

  const expectedSuccess = Math.min(CONCURRENCY, STOCK);

  console.log(yellow("\n== 结果"));
  console.log(`   耗时:         ${elapsed} ms`);
  console.log(`   成功下单:     ${success}`);
  console.log(`   库存不足:     ${notEnough}`);
  console.log(`   其他失败:     ${others.length}`);
  console.log(`   最终库存:     ${finalStock}`);

  let failed = 0;
  const assert = (condition: boolean, text: string): void => {
    if (condition) {
      console.log(`   ${green("PASS")} ${text}`);
    } else {
      console.log(`   ${red("FAIL")} ${text}`);
      failed += 1;
    }
  };

  assert(success === expectedSuccess, `成功数应等于 min(并发, 库存) = ${expectedSuccess}`);
  assert(finalStock === STOCK - success, `最终库存应等于 初始库存 - 成功数 = ${STOCK - success}`);
  assert(finalStock >= 0, "库存没有被扣成负数（未超卖）");
  assert(others.length === 0, "没有出现非预期错误");

  if (others.length > 0) {
    console.log(gray(`   首个非预期错误: ${others[0].raw}`));
  }

  // 清理：取消成功的订单（回补库存），再删商品与分类。
  // 取消失败就不删商品——否则待支付订单会挂在已删除商品上，锁定库存永远还不回去。
  console.log(gray("\n清理测试数据..."));
  let cancelFailed = false;
  for (const order of successOrders) {
    const cancel = await api("POST", `/api/v1/orders/${order.orderId}/cancel`, { token: order.token });
    if (!(cancel.status === 200 && cancel.body && cancel.body.code === 0)) {
      cancelFailed = true;
      console.log(yellow(`   取消订单 ${order.orderId} 失败: ${cancel.raw}`));
    }
  }
  if (cancelFailed) {
    console.log(yellow("   有订单取消失败，保留商品与分类以便排查"));
  } else {
    await api("DELETE", `/api/v1/products/${productId}`, { token: sellerToken });
    await api("DELETE", `/api/v1/categories/${categoryId}`, { token: sellerToken });
  }

  console.log("");
  if (failed === 0) {
    console.log(green("压测通过：库存一致，未发生超卖"));
    process.exit(0);
  }
  console.log(red(`压测失败：${failed} 项断言未通过`));
  process.exit(1);
}

main().catch((error: unknown) => {
  console.error(red(`脚本异常: ${String(error)}`));
  process.exit(1);
});
