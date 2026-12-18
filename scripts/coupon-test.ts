/**
 * 优惠券测试（TypeScript + ts-node，兼容 Node 14）
 *
 * 覆盖优惠券主链路：
 *   1. 未登录访问 → 401 / 10003；普通用户访问管理端 → 403 / 10004
 *   2. 管理端创建参数校验：库存、门槛必须大于面额、时间格式
 *   3. 领取：成功、重复领取、未开始、已过期、售罄
 *   4. 并发领取限量券只成功一人，已领数不超发
 *   5. 我的优惠券状态：available / used / expired
 *   6. 下单：门槛不足、他人券、过期券、停发券、已使用券
 *   7. 金额：original_amount / discount_amount / total_amount / coupon_title
 *   8. 取消退回后可复用；支付后保持已使用；幂等重放不重复核销
 *   9. 并发使用同一张券只成功一单；停发只影响领取，不影响已领取的券
 *  10. 管理端停发/按状态筛选
 *
 * 运行（需服务已启动、MySQL/Redis 容器在跑）：
 *   cd scripts
 *   npx ts-node --transpile-only coupon-test.ts
 *
 * 清理说明：脚本会取消自己创建的待支付订单、停发本次创建的优惠券、删除测试商品和分类；
 * 已支付的订单、用户券与优惠券模板会保留（优惠券已停发，不影响用户端列表）。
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

interface CouponPayload {
  title: string;
  amount: string;
  min_order_amount: string;
  total_stock: number;
  start_at: string;
  end_at: string;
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

function mysqlExec(sql: string): void {
  try {
    execFileSync(
      "docker",
      ["exec", MYSQL_CONTAINER, "mysql", `-u${MYSQL_USER}`, `-p${MYSQL_PASSWORD}`, MYSQL_DB, "-e", sql],
      { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] },
    );
  } catch (error: any) {
    const stderr = error && error.stderr ? String(error.stderr) : String(error);
    throw new Error(`执行 SQL 失败（docker exec ${MYSQL_CONTAINER} mysql ...）: ${stderr.trim()}`);
  }
}

function grantAdmin(target: string): void {
  mysqlExec(`UPDATE users SET role = 1 WHERE username = '${target}'`);
}

async function registerAndLogin(username: string, nickname: string): Promise<string> {
  const register = await api("POST", "/api/v1/users", {
    body: { username, password: PASSWORD, nickname },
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

function minutesFromNow(minutes: number): string {
  return new Date(Date.now() + minutes * 60 * 1000).toISOString();
}

async function createCoupon(token: string, payload: CouponPayload): Promise<any> {
  const result = await api("POST", "/api/v1/admin/coupons", { token, body: payload });
  return mustData(result, `创建优惠券 ${payload.title}`);
}

function claimCoupon(token: string, couponID: number): Promise<ApiResult> {
  return api("POST", `/api/v1/coupons/${couponID}/claim`, { token });
}

async function listMine(token: string): Promise<any[]> {
  const result = await api("GET", "/api/v1/coupons/mine", { token });
  const data = mustData(result, "查询我的优惠券");
  if (!Array.isArray(data)) {
    throw new Error(`我的优惠券返回不是数组: ${result.raw}`);
  }
  return data as any[];
}

function findMine(list: any[], couponID: number): any {
  return list.find((item: any) => item.coupon_id === couponID);
}

async function addToCart(token: string, productID: number, quantity: number): Promise<any> {
  const result = await api("POST", "/api/v1/cart/items", {
    token,
    body: { product_id: productID, quantity },
  });
  return mustData(result, `加购 product=${productID}`);
}

function orderBody(cartItemID: number, extra: { user_coupon_id?: number } = {}): any {
  return {
    cart_item_ids: [cartItemID],
    receiver_name: "C2 测试",
    receiver_phone: "13800001111",
    receiver_address: "上海市测试路 1 号",
    ...extra,
  };
}

function expireCouponRow(couponID: number): void {
  if (!Number.isSafeInteger(couponID)) {
    throw new Error(`非法优惠券 ID: ${couponID}`);
  }
  mysqlExec(
    `UPDATE coupons SET start_at = DATE_SUB(NOW(), INTERVAL 2 HOUR), end_at = DATE_SUB(NOW(), INTERVAL 1 HOUR) WHERE id = ${couponID}`,
  );
}

async function main(): Promise<void> {
  const suffix = `${Date.now() % 1000000}`;
  const adminUser = `c2admin${suffix}`;
  const buyerUser = `c2buyer${suffix}`;
  const buyer2User = `c2buyer2${suffix}`;
  const stamp = new Date().toISOString().replace(/[-:TZ.]/g, "").slice(0, 14);
  const prefix = `C2-${stamp}`;

  console.log(cyan("优惠券测试"));

  // ---------------------------------------------------------------- 准备数据
  const health = await api("GET", "/healthz");
  if (health.status !== 200) {
    console.log(red("服务不可用，请先启动服务"));
    process.exit(2);
  }

  const adminToken = await registerAndLogin(adminUser, "C2-ADMIN");
  grantAdmin(adminUser);
  const buyerToken = await registerAndLogin(buyerUser, "C2-BUYER");
  const buyer2Token = await registerAndLogin(buyer2User, "C2-BUYER2");

  const category = await api("POST", "/api/v1/categories", {
    token: adminToken,
    body: { name: `C2-CAT-${stamp}`, sort: 1 },
  });
  const categoryId = mustData(category, "创建分类").id;

  const product1 = await api("POST", "/api/v1/products", {
    token: adminToken,
    body: {
      category_id: categoryId,
      name: `C2-P1-${stamp}`,
      description: "coupon test",
      price: "10.00",
      stock: 50,
    },
  });
  const product1Id = mustData(product1, "创建商品 1").id;
  const product2 = await api("POST", "/api/v1/products", {
    token: adminToken,
    body: {
      category_id: categoryId,
      name: `C2-P2-${stamp}`,
      description: "coupon test",
      price: "10.00",
      stock: 50,
    },
  });
  const product2Id = mustData(product2, "创建商品 2").id;
  await api("PATCH", `/api/v1/products/${product1Id}/status`, { token: adminToken, body: { status: 1 } });
  await api("PATCH", `/api/v1/products/${product2Id}/status`, { token: adminToken, body: { status: 1 } });

  // ---------------------------------------------------------------- 1. 鉴权与创建校验
  const anonymousList = await api("GET", "/api/v1/coupons");
  checkCode(anonymousList, 401, 10003, "未登录访问可领券列表被拒（401 / 10003）");

  const anonymousMine = await api("GET", "/api/v1/coupons/mine");
  checkCode(anonymousMine, 401, 10003, "未登录访问我的优惠券被拒（401 / 10003）");

  const activeStart = minutesFromNow(-60);
  const activeEnd = minutesFromNow(180);
  const validPayload = {
    title: `${prefix}-BAD`,
    amount: "1.00",
    min_order_amount: "10.00",
    total_stock: 5,
    start_at: activeStart,
    end_at: activeEnd,
  };

  const forbiddenCreate = await api("POST", "/api/v1/admin/coupons", {
    token: buyerToken,
    body: validPayload,
  });
  checkCode(forbiddenCreate, 403, 10004, "普通用户创建优惠券被拒（403 / 10004）");

  const badStock = await api("POST", "/api/v1/admin/coupons", {
    token: adminToken,
    body: { ...validPayload, title: `${prefix}-BADSTOCK`, total_stock: 0 },
  });
  checkCode(badStock, 400, 10001, "发放总量为 0 被拒（400 / 10001）");

  const badThreshold = await api("POST", "/api/v1/admin/coupons", {
    token: adminToken,
    body: { ...validPayload, title: `${prefix}-BADTHRESHOLD`, amount: "5.00", min_order_amount: "5.00" },
  });
  checkCode(badThreshold, 400, 10001, "门槛不大于面额被拒（400 / 10001）");

  const badTime = await api("POST", "/api/v1/admin/coupons", {
    token: adminToken,
    body: { ...validPayload, title: `${prefix}-BADTIME`, start_at: "not-a-time" },
  });
  checkCode(badTime, 400, 10001, "非法时间格式被拒（400 / 10001）");

  // ---------------------------------------------------------------- 2. 创建优惠券
  const mainTitle = `${prefix}-MAIN`;
  const mainCreate = await api("POST", "/api/v1/admin/coupons", {
    token: adminToken,
    body: {
      title: mainTitle,
      amount: "5.00",
      min_order_amount: "20.00",
      total_stock: 50,
      start_at: activeStart,
      end_at: activeEnd,
    },
  });
  checkCode(mainCreate, 200, 0, "管理端创建满减券");
  const main = mustData(mainCreate, "创建主优惠券");
  check(
    main.amount === "5.00" &&
      main.min_order_amount === "20.00" &&
      main.total_stock === 50 &&
      main.issued_count === 0 &&
      main.status === 1 &&
      main.claimed === false,
    "创建后金额、门槛、库存、状态正确",
    JSON.stringify(main),
  );

  const mainList = mustData(
    await api("GET", `/api/v1/admin/coupons?page=1&size=50&keyword=${encodeURIComponent(mainTitle)}`, {
      token: adminToken,
    }),
    "管理端查询优惠券",
  );
  check(
    Array.isArray(mainList.list) && mainList.total >= 1 && mainList.list.some((item: any) => item.id === main.id),
    "管理端按关键词筛选到新建优惠券",
    JSON.stringify(mainList),
  );

  const raceTitle = `${prefix}-RACE`;
  const raceCoupon = await createCoupon(adminToken, {
    title: raceTitle,
    amount: "1.00",
    min_order_amount: "10.00",
    total_stock: 1,
    start_at: activeStart,
    end_at: activeEnd,
  });
  const futureCoupon = await createCoupon(adminToken, {
    title: `${prefix}-FUTURE`,
    amount: "1.00",
    min_order_amount: "10.00",
    total_stock: 10,
    start_at: minutesFromNow(30),
    end_at: activeEnd,
  });
  const expiringCoupon = await createCoupon(adminToken, {
    title: `${prefix}-EXPIRING`,
    amount: "1.00",
    min_order_amount: "10.00",
    total_stock: 10,
    start_at: activeStart,
    end_at: minutesFromNow(5),
  });
  const stopTitle = `${prefix}-STOP`;
  const stopCoupon = await createCoupon(adminToken, {
    title: stopTitle,
    amount: "1.00",
    min_order_amount: "10.00",
    total_stock: 5,
    start_at: activeStart,
    end_at: activeEnd,
  });
  const raceUseCoupon = await createCoupon(adminToken, {
    title: `${prefix}-RACEUSE`,
    amount: "1.00",
    min_order_amount: "10.00",
    total_stock: 10,
    start_at: activeStart,
    end_at: activeEnd,
  });

  // ---------------------------------------------------------------- 3. 领取与状态
  const claimExpiring = await claimCoupon(buyerToken, expiringCoupon.id);
  checkCode(claimExpiring, 200, 0, "买家领取即将过期的券");
  expireCouponRow(expiringCoupon.id);

  const buyerCoupons = mustData(await api("GET", "/api/v1/coupons", { token: buyerToken }), "查询可领券");
  const mainItemBefore = Array.isArray(buyerCoupons)
    ? buyerCoupons.find((item: any) => item.id === main.id)
    : undefined;
  const futureItem = Array.isArray(buyerCoupons)
    ? buyerCoupons.find((item: any) => item.id === futureCoupon.id)
    : undefined;
  const expiredItem = Array.isArray(buyerCoupons)
    ? buyerCoupons.find((item: any) => item.id === expiringCoupon.id)
    : undefined;
  check(
    Boolean(mainItemBefore && mainItemBefore.claimed === false && futureItem && !expiredItem),
    "可领列表：主券未领、未开始券可见、过期券被排除",
    JSON.stringify(buyerCoupons),
  );

  const claimMain = await claimCoupon(buyerToken, main.id);
  checkCode(claimMain, 200, 0, "买家领取满减券");

  const buyerCouponsAfter = mustData(
    await api("GET", "/api/v1/coupons", { token: buyerToken }),
    "查询领取后的可领券",
  );
  const mainItemAfter = Array.isArray(buyerCouponsAfter)
    ? buyerCouponsAfter.find((item: any) => item.id === main.id)
    : undefined;
  check(
    Boolean(mainItemAfter && mainItemAfter.claimed === true),
    "领取后可领列表标记 claimed=true",
    JSON.stringify(buyerCouponsAfter),
  );

  const duplicateClaim = await claimCoupon(buyerToken, main.id);
  checkCode(duplicateClaim, 409, 40012, "重复领取同一张券被拒（409 / 40012）");

  const buyer2ClaimMain = await claimCoupon(buyer2Token, main.id);
  checkCode(buyer2ClaimMain, 200, 0, "第二个用户可领取同一张券");

  let mine = await listMine(buyerToken);
  const mineMain = findMine(mine, main.id);
  const mineExpired = findMine(mine, expiringCoupon.id);
  check(
    Boolean(mineMain && mineMain.state === "available" && mineExpired && mineExpired.state === "expired"),
    "我的优惠券状态：可用与已过期",
    JSON.stringify(mine),
  );

  const buyer2Mine = await listMine(buyer2Token);
  const buyer2Main = findMine(buyer2Mine, main.id);
  if (!buyer2Main) {
    throw new Error("第二个用户的我的优惠券缺少主券");
  }

  const futureClaim = await claimCoupon(buyerToken, futureCoupon.id);
  checkCode(futureClaim, 400, 40013, "未开始的券不能领取（400 / 40013）");

  const expiredClaim = await claimCoupon(buyer2Token, expiringCoupon.id);
  checkCode(expiredClaim, 400, 40013, "已过期的券不能领取（400 / 40013）");

  const raceResults = await Promise.all([
    claimCoupon(buyerToken, raceCoupon.id),
    claimCoupon(buyer2Token, raceCoupon.id),
  ]);
  const raceWinners = raceResults.filter((result) => result.status === 200 && result.body && result.body.code === 0);
  const raceLosses = raceResults.filter(
    (result) => result.status === 409 && result.body && result.body.code === 40011,
  );
  check(
    raceWinners.length === 1 && raceLosses.length === 1,
    "并发领取限量券只有一人成功",
    raceResults.map((result) => result.raw).join(" | "),
  );
  const raceWinnerIndex = raceResults.findIndex(
    (result) => result.status === 200 && result.body && result.body.code === 0,
  );
  const raceLoserToken = raceWinnerIndex === 0 ? buyer2Token : buyerToken;
  const raceRetry = await claimCoupon(raceLoserToken, raceCoupon.id);
  checkCode(raceRetry, 409, 40011, "库存为 0 时再领取提示已领完（409 / 40011）");

  const raceAdminList = mustData(
    await api("GET", `/api/v1/admin/coupons?page=1&size=50&keyword=${encodeURIComponent(raceTitle)}`, {
      token: adminToken,
    }),
    "查询限量券",
  );
  const raceRow = Array.isArray(raceAdminList.list)
    ? raceAdminList.list.find((item: any) => item.id === raceCoupon.id)
    : undefined;
  check(Boolean(raceRow && raceRow.issued_count === 1), "并发领取后已领数恰好为 1", JSON.stringify(raceRow));

  // ---------------------------------------------------------------- 4. 下单校验与核销
  const cart1 = await addToCart(buyerToken, product1Id, 1);

  const expiredOrder = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: orderBody(cart1.id, { user_coupon_id: mineExpired.id }),
  });
  checkCode(expiredOrder, 400, 40013, "过期券不能用于下单（400 / 40013）");

  const foreignCouponOrder = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: orderBody(cart1.id, { user_coupon_id: buyer2Main.id }),
  });
  checkCode(foreignCouponOrder, 404, 40010, "不能使用别人的优惠券（404 / 40010）");

  const lowThresholdOrder = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: orderBody(cart1.id, { user_coupon_id: mineMain.id }),
  });
  checkCode(lowThresholdOrder, 400, 40014, "未达门槛不能使用优惠券（400 / 40014）");

  const updateCart = await api("PUT", `/api/v1/cart/items/${cart1.id}`, {
    token: buyerToken,
    body: { quantity: 2 },
  });
  checkCode(updateCart, 200, 0, "购物车数量改为 2，商品小计 20 元");

  const createOrder1 = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: orderBody(cart1.id, { user_coupon_id: mineMain.id }),
  });
  checkCode(createOrder1, 200, 0, "达到门槛后使用优惠券下单");
  const order1 = mustData(createOrder1, "使用优惠券下单");
  check(
    order1.original_amount === "20.00" &&
      order1.discount_amount === "5.00" &&
      order1.total_amount === "15.00" &&
      order1.coupon_title === mainTitle,
    "订单记录原价、优惠、实付与券名快照",
    JSON.stringify(order1),
  );

  const order1Detail = mustData(
    await api("GET", `/api/v1/orders/${order1.id}`, { token: buyerToken }),
    "查询使用优惠券的订单",
  );
  check(
    order1Detail.original_amount === "20.00" &&
      order1Detail.discount_amount === "5.00" &&
      order1Detail.total_amount === "15.00",
    "订单详情接口返回优惠字段",
    JSON.stringify(order1Detail),
  );

  mine = await listMine(buyerToken);
  const mineMainUsed = findMine(mine, main.id);
  check(
    Boolean(mineMainUsed && mineMainUsed.state === "used" && mineMainUsed.order_id === order1.id),
    "下单后优惠券变为已使用并绑定订单",
    JSON.stringify(mineMainUsed),
  );

  const cancelOrder1 = await api("POST", `/api/v1/orders/${order1.id}/cancel`, { token: buyerToken });
  checkCode(cancelOrder1, 200, 0, "取消使用优惠券的订单");

  mine = await listMine(buyerToken);
  const mineMainReleased = findMine(mine, main.id);
  check(
    Boolean(mineMainReleased && mineMainReleased.state === "available" && !mineMainReleased.order_id),
    "取消订单后优惠券退回为可用",
    JSON.stringify(mineMainReleased),
  );

  const cart2 = await addToCart(buyerToken, product1Id, 2);
  const createOrder2 = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: orderBody(cart2.id, { user_coupon_id: mineMain.id }),
  });
  checkCode(createOrder2, 200, 0, "取消退回的优惠券可再次使用");
  const order2 = mustData(createOrder2, "再次使用优惠券下单");

  const payOrder2 = await api("POST", `/api/v1/orders/${order2.id}/pay`, { token: buyerToken });
  checkCode(payOrder2, 200, 0, "支付使用优惠券的订单");

  mine = await listMine(buyerToken);
  const mineMainPaid = findMine(mine, main.id);
  check(
    Boolean(mineMainPaid && mineMainPaid.state === "used" && mineMainPaid.order_id === order2.id),
    "支付后优惠券保持已使用",
    JSON.stringify(mineMainPaid),
  );

  const cartUsed = await addToCart(buyerToken, product1Id, 1);
  const usedCouponOrder = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: orderBody(cartUsed.id, { user_coupon_id: mineMain.id }),
  });
  checkCode(usedCouponOrder, 400, 40013, "已使用的优惠券不能再次使用（400 / 40013）");
  await api("DELETE", "/api/v1/cart", { token: buyerToken });

  // ---------------------------------------------------------------- 5. 停发只影响领取
  const claimStop = await claimCoupon(buyerToken, stopCoupon.id);
  checkCode(claimStop, 200, 0, "买家领取停发测试券");

  mine = await listMine(buyerToken);
  const mineStop = findMine(mine, stopCoupon.id);
  if (!mineStop) {
    throw new Error("买家的我的优惠券缺少停发测试券");
  }

  const stopResult = await api("PATCH", `/api/v1/admin/coupons/${stopCoupon.id}/status`, {
    token: adminToken,
    body: { status: 0 },
  });
  checkCode(stopResult, 200, 0, "管理端停发优惠券");

  const stoppedClaim = await claimCoupon(buyer2Token, stopCoupon.id);
  checkCode(stoppedClaim, 400, 40013, "停发后未领取用户不能再领（400 / 40013）");

  const cartStop = await addToCart(buyerToken, product1Id, 1);
  const stopOrderResp = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: orderBody(cartStop.id, { user_coupon_id: mineStop.id }),
  });
  checkCode(stopOrderResp, 200, 0, "停发后已领取的券仍可使用");
  const stopOrder = mustData(stopOrderResp, "使用停发券下单");
  check(
    stopOrder.original_amount === "10.00" &&
      stopOrder.discount_amount === "1.00" &&
      stopOrder.total_amount === "9.00",
    "停发券下单仍按面额优惠",
    JSON.stringify(stopOrder),
  );

  const cancelStopOrder = await api("POST", `/api/v1/orders/${stopOrder.id}/cancel`, { token: buyerToken });
  checkCode(cancelStopOrder, 200, 0, "取消使用停发券的订单");

  mine = await listMine(buyerToken);
  const mineStopAfter = findMine(mine, stopCoupon.id);
  check(
    Boolean(mineStopAfter && mineStopAfter.state === "available"),
    "取消订单后停发券退回为可用",
    JSON.stringify(mineStopAfter),
  );

  const stoppedList = mustData(
    await api("GET", `/api/v1/admin/coupons?page=1&size=50&status=0&keyword=${encodeURIComponent(stopTitle)}`, {
      token: adminToken,
    }),
    "按停发状态查询",
  );
  check(
    Array.isArray(stoppedList.list) &&
      stoppedList.list.some((item: any) => item.id === stopCoupon.id) &&
      stoppedList.list.every((item: any) => item.status === 0),
    "管理端按停发状态筛选只返回停发券",
    JSON.stringify(stoppedList),
  );

  // ---------------------------------------------------------------- 6. 并发用券
  const claimRaceUse = await claimCoupon(buyerToken, raceUseCoupon.id);
  checkCode(claimRaceUse, 200, 0, "买家领取并发用券测试券");

  mine = await listMine(buyerToken);
  const mineRaceUse = findMine(mine, raceUseCoupon.id);
  if (!mineRaceUse) {
    throw new Error("买家的我的优惠券缺少并发用券测试券");
  }

  const useCart1 = await addToCart(buyerToken, product1Id, 1);
  const useCart2 = await addToCart(buyerToken, product2Id, 1);
  const concurrentOrders = await Promise.all([
    api("POST", "/api/v1/orders", {
      token: buyerToken,
      body: orderBody(useCart1.id, { user_coupon_id: mineRaceUse.id }),
    }),
    api("POST", "/api/v1/orders", {
      token: buyerToken,
      body: orderBody(useCart2.id, { user_coupon_id: mineRaceUse.id }),
    }),
  ]);
  const useWinnerIndex = concurrentOrders.findIndex(
    (result) => result.status === 200 && result.body && result.body.code === 0,
  );
  const useLoser = concurrentOrders.find(
    (result) => result.status === 400 && result.body && result.body.code === 40013,
  );
  check(
    useWinnerIndex !== -1 && useLoser !== undefined,
    "并发使用同一张券只成功一单",
    concurrentOrders.map((result) => result.raw).join(" | "),
  );
  if (useWinnerIndex === -1) {
    throw new Error("并发用券没有成功订单");
  }
  const useWinnerOrder = mustData(concurrentOrders[useWinnerIndex], "并发用券订单");
  const useLoserCartID = useWinnerIndex === 0 ? useCart2.id : useCart1.id;

  mine = await listMine(buyerToken);
  const mineRaceUseUsed = findMine(mine, raceUseCoupon.id);
  check(
    Boolean(mineRaceUseUsed && mineRaceUseUsed.state === "used" && mineRaceUseUsed.order_id === useWinnerOrder.id),
    "并发用券成功后券绑定唯一订单",
    JSON.stringify(mineRaceUseUsed),
  );

  const cancelUseWinner = await api("POST", `/api/v1/orders/${useWinnerOrder.id}/cancel`, {
    token: buyerToken,
  });
  checkCode(cancelUseWinner, 200, 0, "取消并发用券的成功订单");

  mine = await listMine(buyerToken);
  const mineRaceUseReleased = findMine(mine, raceUseCoupon.id);
  check(
    Boolean(mineRaceUseReleased && mineRaceUseReleased.state === "available"),
    "取消后并发用券退回为可用",
    JSON.stringify(mineRaceUseReleased),
  );

  // ---------------------------------------------------------------- 7. 幂等重放不重复核销
  const idemKey = `c2-${stamp}-${suffix}`;
  const idemBody = orderBody(useLoserCartID, { user_coupon_id: mineRaceUse.id });
  const idemCreate = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: idemBody,
    headers: { "Idempotency-Key": idemKey },
  });
  checkCode(idemCreate, 200, 0, "带 Idempotency-Key 使用优惠券下单");
  const idemOrder = mustData(idemCreate, "幂等下单");

  const idemReplay = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: idemBody,
    headers: { "Idempotency-Key": idemKey },
  });
  check(
    idemReplay.status === 200 &&
      Boolean(idemReplay.body && idemReplay.body.code === 0) &&
      Boolean(dataOf(idemReplay) && dataOf(idemReplay).id === idemOrder.id),
    "幂等重放返回同一笔订单",
    idemReplay.raw,
  );

  mine = await listMine(buyerToken);
  const mineRaceUseIdem = findMine(mine, raceUseCoupon.id);
  check(
    Boolean(mineRaceUseIdem && mineRaceUseIdem.state === "used" && mineRaceUseIdem.order_id === idemOrder.id),
    "幂等重放不会重复核销优惠券",
    JSON.stringify(mineRaceUseIdem),
  );

  const cancelIdemOrder = await api("POST", `/api/v1/orders/${idemOrder.id}/cancel`, { token: buyerToken });
  checkCode(cancelIdemOrder, 200, 0, "取消幂等优惠券订单");

  // ---------------------------------------------------------------- 清理
  for (const couponID of [
    main.id,
    raceCoupon.id,
    futureCoupon.id,
    expiringCoupon.id,
    stopCoupon.id,
    raceUseCoupon.id,
  ]) {
    await api("PATCH", `/api/v1/admin/coupons/${couponID}/status`, {
      token: adminToken,
      body: { status: 0 },
    });
  }
  await api("DELETE", "/api/v1/cart", { token: buyerToken });
  await api("DELETE", `/api/v1/products/${product2Id}`, { token: adminToken });
  await api("DELETE", `/api/v1/products/${product1Id}`, { token: adminToken });
  await api("DELETE", `/api/v1/categories/${categoryId}`, { token: adminToken });

  console.log(`\n${cyan("===")} 检查 ${checks} 项，失败 ${failures} 项`);
  if (failures > 0) {
    console.log(gray("提示：优惠券规则、错误码或金额字段变化时，请同步更新本脚本与文档"));
  }
  process.exit(failures === 0 ? 0 : 1);
}

main().catch((error) => {
  console.log(red(`优惠券测试异常: ${String(error)}`));
  process.exit(2);
});
