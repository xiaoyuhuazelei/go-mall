/**
 * 商城接口端到端冒烟测试（TypeScript + ts-node，兼容 Node 14）
 *
 * 准备：
 *   cd scripts
 *   npm install
 *
 * 运行：
 *   npx ts-node --transpile-only smoke.ts
 *   npm run smoke
 *
 * 参数：
 *   --base-url http://127.0.0.1:8080   服务地址
 *   --password 123456                  测试账号密码
 *   --keep-data                        跑完保留测试数据，不做清理
 *   --mysql-container mall-mysql       授予管理员用的 MySQL 容器（docker exec）
 *   --mysql-user root / --mysql-password 123456 / --mysql-db mall
 *
 * 说明：管理接口需要管理员角色，脚本注册测试账号后会用 docker exec 改库授予 role=1；
 *      生产环境由运维执行同样的 UPDATE，应用不提供任何自助提权接口。
 *
 * 说明：Node 14 没有全局 fetch，这里用 http/https 模块手写请求，零运行时依赖。
 */

import * as http from "http";
import * as https from "https";
import { URL } from "url";
import { execFileSync } from "child_process";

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
const KEEP_DATA = argv.includes("--keep-data");
const MYSQL_CONTAINER = argValue("mysql-container", "mall-mysql");
const MYSQL_USER = argValue("mysql-user", "root");
const MYSQL_PASSWORD = argValue("mysql-password", "123456");
const MYSQL_DB = argValue("mysql-db", "mall");

// 测试账号需要管理员权限：直接改库授予（生产环境由运维执行同样的 UPDATE）。
// 不给注册接口留提权入口，否则任何人都能把自己变成管理员。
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
        timeout: 15000,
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
          resolve({ status: response.statusCode || 0, body, raw, headers: response.headers });
        });
      },
    );

    request.on("timeout", () => request.destroy(new Error("请求超时（15s）")));
    request.on("error", (error: Error) => resolve({ status: 0, body: null, raw: String(error), headers: {} }));

    if (payload) {
      request.write(payload);
    }
    request.end();
  });
}

async function main(): Promise<void> {
  const stamp = new Date()
    .toISOString()
    .replace(/[-:TZ.]/g, "")
    .slice(0, 14);
  const username = `smoke${stamp}`;
  const categoryName = `CAT-SMOKE-${stamp}`;
  const productName = `PHONE-SMOKE-${stamp}`;

  let token: string | undefined;
  let categoryId: number | undefined;
  let productId: number | undefined;
  let zeroStockProductId: number | undefined;

  // ------------------------------------------------------------ 0. 健康检查
  step(`0. 健康检查 ${BASE_URL}/healthz`);
  const health = await api("GET", "/healthz");
  if (health.status !== 200) {
    console.log(yellow("服务不可用，请先启动： go run ./cmd/api -config config/config.yaml"));
    console.log(gray(`返回: ${health.raw}`));
    process.exit(2);
  }
  pass("服务已就绪");

  // ------------------------------------------------------------ 1. 注册 / 登录
  step(`1. 注册用户 ${username}`);
  const register = await api("POST", "/api/v1/users", {
    body: { username, password: PASSWORD, nickname: "SMOKE" },
  });
  if (register.body && register.body.code === 20002) {
    console.log(gray("  用户已存在，跳过注册"));
  } else {
    checkCode(register, 200, 0, "注册成功");
  }

  step("2. 授予管理员并登录");
  grantAdmin(username);
  const login = await api("POST", "/api/v1/auth/login", {
    body: { username, password: PASSWORD },
  });
  checkCode(login, 200, 0, "登录成功");
  const loginData = dataOf(login);
  token = loginData ? loginData.token : undefined;
  check(Boolean(token), "拿到 token");
  check(
    Boolean(loginData && loginData.user) && loginData.user.password === undefined,
    "登录响应不含 password 字段",
  );
  check(
    Boolean(loginData && loginData.user) && loginData.user.role === 1,
    "管理员登录响应 role=1",
  );

  // ------------------------------------------------------------ 3. 鉴权
  step("3. 鉴权行为");
  const profile = await api("GET", "/api/v1/profile", { token });
  checkCode(profile, 200, 0, "带 token 访问 /profile");
  const profileData = dataOf(profile);
  check(Boolean(profileData) && profileData.username === username, "返回的用户是当前登录用户");

  const anonymous = await api("GET", "/api/v1/profile");
  checkCode(anonymous, 401, 10003, "不带 token 返回 401");

  const badToken = await api("GET", "/api/v1/profile", { token: "not-a-real-token" });
  checkCode(badToken, 401, 20004, "伪造 token 返回 401");

  const unauthorizedWrite = await api("POST", "/api/v1/categories", {
    body: { name: `NOAUTH-${stamp}` },
  });
  checkCode(unauthorizedWrite, 401, 10003, "未登录写接口返回 401");

  // 普通用户不能碰管理接口：注册接口永远只产生 role=0
  const normalUsername = `smokeu${stamp}`;
  const normalRegister = await api("POST", "/api/v1/users", {
    body: { username: normalUsername, password: PASSWORD, nickname: "SMOKE-NORMAL" },
  });
  if (!(normalRegister.body && normalRegister.body.code === 20002)) {
    checkCode(normalRegister, 200, 0, "注册普通用户");
  }
  const normalLogin = await api("POST", "/api/v1/auth/login", {
    body: { username: normalUsername, password: PASSWORD },
  });
  const normalLoginData = dataOf(normalLogin);
  const normalToken = normalLoginData ? normalLoginData.token : undefined;
  const normalWrite = await api("POST", "/api/v1/categories", {
    token: normalToken,
    body: { name: `FORBID-${stamp}` },
  });
  checkCode(normalWrite, 403, 10004, "普通用户写分类返回 403");
  const normalList = await api("GET", "/api/v1/users", { token: normalToken });
  checkCode(normalList, 403, 10004, "普通用户查用户列表返回 403");

  // ------------------------------------------------------------ 4. 分类
  step("4. 分类");
  const category = await api("POST", "/api/v1/categories", {
    token,
    body: { name: categoryName, sort: 1 },
  });
  checkCode(category, 200, 0, "创建分类");
  const categoryData = dataOf(category);
  categoryId = categoryData ? categoryData.id : undefined;

  const duplicated = await api("POST", "/api/v1/categories", {
    token,
    body: { name: categoryName, sort: 2 },
  });
  checkCode(duplicated, 409, 30002, "同名分类被拒绝");

  const categoryList = await api("GET", "/api/v1/categories");
  checkCode(categoryList, 200, 0, "分类列表");

  // ------------------------------------------------------------ 5. 创建商品
  step("5. 创建商品");
  const product = await api("POST", "/api/v1/products", {
    token,
    body: {
      category_id: categoryId,
      name: productName,
      description: "smoke test product",
      price: "5999.00",
      stock: 10,
    },
  });
  checkCode(product, 200, 0, "创建商品");
  const productData = dataOf(product);
  productId = productData ? productData.id : undefined;

  check(Boolean(productData) && productData.status === 0, "新商品默认下架");
  check(Boolean(productData) && productData.price === "5999.00", "价格按「元」字符串返回");

  const badPrice = await api("POST", "/api/v1/products", {
    token,
    body: { category_id: categoryId, name: `BADPRICE-${stamp}`, price: "12.345", stock: 1 },
  });
  checkCode(badPrice, 400, 30006, "三位小数价格被拒绝");

  const missingCategory = await api("POST", "/api/v1/products", {
    token,
    body: { category_id: 999999, name: `NOCAT-${stamp}`, price: "1.00", stock: 1 },
  });
  checkCode(missingCategory, 404, 30001, "分类不存在被拒绝");

  // ------------------------------------------------------------ 6. 上下架
  step("6. 上下架与列表");
  const keyword = encodeURIComponent(productName);

  const beforePublish = await api("GET", `/api/v1/products?keyword=${keyword}`);
  checkCode(beforePublish, 200, 0, "列表查询");
  const beforeData = dataOf(beforePublish);
  check(Boolean(beforeData) && Number(beforeData.total) === 0, "下架商品不出现在公开列表");

  const publish = await api("PATCH", `/api/v1/products/${productId}/status`, {
    token,
    body: { status: 1 },
  });
  checkCode(publish, 200, 0, "上架商品");

  const afterPublish = await api("GET", `/api/v1/products?keyword=${keyword}`);
  const afterData = dataOf(afterPublish);
  check(Boolean(afterData) && Number(afterData.total) === 1, "上架后列表可见");

  const listed = afterData && afterData.list ? afterData.list[0] : undefined;
  check(Boolean(listed) && listed.price === "5999.00", "列表价格正确");
  check(Boolean(listed) && listed.category_name === categoryName, "列表带分类名");

  const zeroStock = await api("POST", "/api/v1/products", {
    token,
    body: { category_id: categoryId, name: `ZEROSTOCK-${stamp}`, price: "1.00", stock: 0 },
  });
  const zeroStockData = dataOf(zeroStock);
  zeroStockProductId = zeroStockData ? zeroStockData.id : undefined;

  const publishZero = await api("PATCH", `/api/v1/products/${zeroStockProductId}/status`, {
    token,
    body: { status: 1 },
  });
  checkCode(publishZero, 400, 30007, "库存为 0 无法上架");

  // ------------------------------------------------------------ 7. 详情 / 更新
  step("7. 详情与更新");
  const detail = await api("GET", `/api/v1/products/${productId}`);
  checkCode(detail, 200, 0, "商品详情");
  check(detail.headers["x-cache"] === "MISS", "首次查询未命中缓存（X-Cache: MISS）");
  const detailData = dataOf(detail);
  check(Boolean(detailData) && detailData.category_name === categoryName, "详情带分类名");
  check(Boolean(detailData) && Number(detailData.stock) === 10, "详情库存正确");

  const update = await api("PUT", `/api/v1/products/${productId}`, {
    token,
    body: { price: "4999.50" },
  });
  checkCode(update, 200, 0, "更新价格");

  const detailAfter = await api("GET", `/api/v1/products/${productId}`);
  const detailAfterData = dataOf(detailAfter);
  check(Boolean(detailAfterData) && detailAfterData.price === "4999.50", "价格更新生效");
  check(Boolean(detailAfterData) && detailAfterData.name === productName, "未传的字段保持不变");
  check(detailAfter.headers["x-cache"] === "MISS", "更新后缓存被删除（X-Cache: MISS）");

  const detailCached = await api("GET", `/api/v1/products/${productId}`);
  check(detailCached.headers["x-cache"] === "HIT", "再次查询命中缓存（X-Cache: HIT）");

  // 分类改名 → 该分类下商品缓存应被失效（category_name 立即更新）
  const renamedCategory = `${categoryName}-V2`;
  const renameCategory = await api("PUT", `/api/v1/categories/${categoryId}`, {
    token,
    body: { name: renamedCategory },
  });
  checkCode(renameCategory, 200, 0, "重命名分类");

  const detailAfterRename = await api("GET", `/api/v1/products/${productId}`);
  const detailAfterRenameData = dataOf(detailAfterRename);
  check(
    detailAfterRename.headers["x-cache"] === "MISS",
    "分类变更后商品缓存失效（X-Cache: MISS）",
  );
  check(
    Boolean(detailAfterRenameData) && detailAfterRenameData.category_name === renamedCategory,
    "商品详情立即显示新分类名",
  )

  const missingFirst = await api("GET", "/api/v1/products/99999999");
  checkCode(missingFirst, 404, 30005, "不存在的商品返回 404");
  const missingSecond = await api("GET", "/api/v1/products/99999999");
  checkCode(missingSecond, 404, 30005, "再次查询仍返回 404");
  check(missingSecond.headers["x-cache"] === "HIT", "空值被缓存，防止穿透");

  // ------------------------------------------------------------ 8. 购物车
  step("8. 购物车");
  const addCart = await api("POST", "/api/v1/cart/items", {
    token,
    body: { product_id: productId, quantity: 2 },
  });
  checkCode(addCart, 200, 0, "加入购物车");
  const cartData = dataOf(addCart);
  const cartItemId = cartData ? cartData.id : undefined;

  const addAgain = await api("POST", "/api/v1/cart/items", {
    token,
    body: { product_id: productId, quantity: 1 },
  });
  const addAgainData = dataOf(addAgain);
  check(Boolean(addAgainData) && addAgainData.quantity === 3, "重复加购累加数量");

  const cartList = await api("GET", "/api/v1/cart", { token });
  checkCode(cartList, 200, 0, "购物车列表");
  const cartListData = dataOf(cartList);
  check(Boolean(cartListData) && cartListData.length === 1, "购物车有 1 项");
  check(
    Boolean(cartListData && cartListData[0]) && cartListData[0].amount === "14998.50",
    "购物车金额按当前价计算",
  );

  const updateCart = await api("PUT", `/api/v1/cart/items/${cartItemId}`, {
    token,
    body: { quantity: 2 },
  });
  checkCode(updateCart, 200, 0, "修改购物车数量");

  const updateCartNoop = await api("PUT", `/api/v1/cart/items/${cartItemId}`, {
    token,
    body: { quantity: 2 },
  });
  checkCode(updateCartNoop, 200, 0, "数量不变时更新购物车仍返回成功");

  const cartAfterUpdate = await api("GET", "/api/v1/cart", { token });
  const cartAfterUpdateData = dataOf(cartAfterUpdate);
  check(
    Boolean(cartAfterUpdateData && cartAfterUpdateData[0]) && cartAfterUpdateData[0].quantity === 2,
    "数量已更新为 2",
  );

  const addOffShelf = await api("POST", "/api/v1/cart/items", {
    token,
    body: { product_id: zeroStockProductId, quantity: 1 },
  });
  checkCode(addOffShelf, 400, 40005, "下架商品不能加购");

  // ------------------------------------------------------------ 9. 下单与取消
  step("9. 下单与取消");
  const createOrder = await api("POST", "/api/v1/orders", {
    token,
    body: {
      cart_item_ids: [cartItemId],
      receiver_name: "张三",
      receiver_phone: "13800138000",
      receiver_address: "北京市朝阳区某某路 1 号",
      remark: "smoke",
    },
  });
  checkCode(createOrder, 200, 0, "创建订单");
  const orderData = dataOf(createOrder);
  const orderId = orderData ? orderData.id : undefined;
  check(Boolean(orderData) && orderData.total_amount === "9999.00", "订单金额以数据库价格计算");
  check(Boolean(orderData) && orderData.status === 0, "新订单为待支付");

  const stockAfterOrder = await api("GET", `/api/v1/products/${productId}`);
  const stockAfterOrderData = dataOf(stockAfterOrder);
  check(
    Boolean(stockAfterOrderData) && Number(stockAfterOrderData.stock) === 8,
    "下单后库存扣减到 8",
  );

  const cartAfterOrder = await api("GET", "/api/v1/cart", { token });
  const cartAfterOrderData = dataOf(cartAfterOrder);
  check(Boolean(cartAfterOrderData) && cartAfterOrderData.length === 0, "下单后购物车已清空");

  const orderList = await api("GET", "/api/v1/orders?page=1&size=10", { token });
  checkCode(orderList, 200, 0, "订单列表");
  const orderListData = dataOf(orderList);
  check(Boolean(orderListData) && Number(orderListData.total) >= 1, "订单列表包含新订单");

  const orderDetail = await api("GET", `/api/v1/orders/${orderId}`, { token });
  checkCode(orderDetail, 200, 0, "订单详情");
  const orderDetailData = dataOf(orderDetail);
  check(
    Boolean(orderDetailData && orderDetailData.items) && orderDetailData.items.length === 1,
    "订单详情含 1 条明细",
  );

  const cancelOrder = await api("POST", `/api/v1/orders/${orderId}/cancel`, { token });
  checkCode(cancelOrder, 200, 0, "取消订单");

  const stockAfterCancel = await api("GET", `/api/v1/products/${productId}`);
  const stockAfterCancelData = dataOf(stockAfterCancel);
  check(
    Boolean(stockAfterCancelData) && Number(stockAfterCancelData.stock) === 10,
    "取消后库存回补到 10",
  );

  const cancelAgain = await api("POST", `/api/v1/orders/${orderId}/cancel`, { token });
  checkCode(cancelAgain, 409, 40006, "重复取消被拒绝（状态 CAS）");

  // ------------------------------------------------------------ 9.5 支付
  step("9.5 模拟支付");

  const addForPay = await api("POST", "/api/v1/cart/items", {
    token,
    body: { product_id: productId, quantity: 1 },
  });
  const addForPayData = dataOf(addForPay);
  const payCartItemId = addForPayData ? addForPayData.id : undefined;

  const payOrderCreated = await api("POST", "/api/v1/orders", {
    token,
    body: {
      cart_item_ids: [payCartItemId],
      receiver_name: "李四",
      receiver_phone: "13900139000",
      receiver_address: "上海市浦东新区某某路 2 号",
    },
  });
  checkCode(payOrderCreated, 200, 0, "创建待支付订单");
  const payOrderData = dataOf(payOrderCreated);
  const payOrderId = payOrderData ? payOrderData.id : undefined;

  const pay = await api("POST", `/api/v1/orders/${payOrderId}/pay`, { token });
  checkCode(pay, 200, 0, "支付订单");

  const paidOrder = await api("GET", `/api/v1/orders/${payOrderId}`, { token });
  const paidOrderData = dataOf(paidOrder);
  check(Boolean(paidOrderData) && paidOrderData.status === 1, "订单状态变为已支付");
  check(Boolean(paidOrderData) && Boolean(paidOrderData.paid_at), "记录支付时间");

  const payAgain = await api("POST", `/api/v1/orders/${payOrderId}/pay`, { token });
  checkCode(payAgain, 409, 40006, "重复支付被拒绝（状态 CAS）");

  // ------------------------------------------------------------ 9.6 发货与确认收货
  step("9.6 发货与确认收货");

  const ship = await api("POST", `/api/v1/admin/orders/${payOrderId}/ship`, { token });
  checkCode(ship, 200, 0, "管理员发货");

  const shippedOrder = await api("GET", `/api/v1/orders/${payOrderId}`, { token });
  check(Boolean(dataOf(shippedOrder)) && dataOf(shippedOrder).status === 3, "订单状态变为已发货");

  const shipAgain = await api("POST", `/api/v1/admin/orders/${payOrderId}/ship`, { token });
  checkCode(shipAgain, 409, 40006, "重复发货被拒绝（状态 CAS）");

  const normalShip = await api("POST", `/api/v1/admin/orders/${payOrderId}/ship`, { token: normalToken });
  checkCode(normalShip, 403, 10004, "普通用户不能发货（管理员接口）");

  const normalConfirm = await api("POST", `/api/v1/orders/${payOrderId}/confirm`, { token: normalToken });
  checkCode(normalConfirm, 404, 40003, "不能确认别人的订单（归属校验）");

  const confirm = await api("POST", `/api/v1/orders/${payOrderId}/confirm`, { token });
  checkCode(confirm, 200, 0, "用户确认收货");

  const completedOrder = await api("GET", `/api/v1/orders/${payOrderId}`, { token });
  check(Boolean(dataOf(completedOrder)) && dataOf(completedOrder).status === 4, "订单状态变为已完成");

  const confirmAgain = await api("POST", `/api/v1/orders/${payOrderId}/confirm`, { token });
  checkCode(confirmAgain, 409, 40006, "重复确认收货被拒绝（状态 CAS）");

  // ------------------------------------------------------------ 10. 删除守卫
  step("10. 删除守卫");
  const deleteCategory = await api("DELETE", `/api/v1/categories/${categoryId}`, { token });
  checkCode(deleteCategory, 400, 30004, "分类下有商品，拒绝删除");

  // ------------------------------------------------------------ 11. 清理
  if (KEEP_DATA) {
    console.log(gray(`\n--keep-data 已指定，跳过清理。分类 ID=${categoryId} 商品 ID=${productId}`));
  } else {
    step("11. 清理测试数据");

    const deleteZeroStock = await api("DELETE", `/api/v1/products/${zeroStockProductId}`, { token });
    checkCode(deleteZeroStock, 200, 0, "删除库存为 0 的商品");

    const deleteProduct = await api("DELETE", `/api/v1/products/${productId}`, { token });
    checkCode(deleteProduct, 200, 0, "删除商品");

    const deletedDetail = await api("GET", `/api/v1/products/${productId}`);
    checkCode(deletedDetail, 404, 30005, "已删除商品返回 404");

    const deleteCategoryAgain = await api("DELETE", `/api/v1/categories/${categoryId}`, { token });
    checkCode(deleteCategoryAgain, 200, 0, "商品删除后分类可删除");
  }

  // ------------------------------------------------------------ 汇总
  console.log("");
  if (failures === 0) {
    console.log(green(`全部通过：${checks} 项检查`));
    process.exit(0);
  }
  console.log(red(`失败 ${failures} 项 / 共 ${checks} 项检查`));
  process.exit(1);
}

main().catch((error: unknown) => {
  console.error(red(`脚本异常: ${String(error)}`));
  process.exit(1);
});
