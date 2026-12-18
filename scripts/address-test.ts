/**
 * 收货地址测试（TypeScript + ts-node，兼容 Node 14）
 *
 * 覆盖地址簿与下单地址快照：
 *   1. 未登录访问 → 401 / 10003
 *   2. 参数校验：手机号格式、缺少详细地址 → 400 / 10001
 *   3. 第一条地址自动默认；创建时指定默认会切换旧默认
 *   4. 列表默认地址在前；设置默认、编辑当前默认、编辑内容
 *   5. 地址上限 20 个，第 21 个 → 400 / 10001
 *   6. 越权：编辑/删除/设默认/用别人的地址下单 → 404 / 40009
 *   7. 下单：address_id 生成收货快照，忽略 receiver_* 字段
 *   8. 不传 address_id 也不传 receiver_* → 400 / 10001
 *   9. 删除默认地址自动提升另一条；历史订单快照不变
 *
 * 运行（需服务已启动、MySQL/Redis 容器在跑）：
 *   cd scripts
 *   npx ts-node --transpile-only address-test.ts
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

function fullAddress(address: any): string {
  return `${address.province}${address.city}${address.district}${address.detail}`;
}

async function main(): Promise<void> {
  const suffix = `${Date.now() % 1000000}`;
  const seller = `addrseller${suffix}`;
  const buyer = `addrbuyer${suffix}`;
  const stamp = new Date().toISOString().replace(/[-:TZ.]/g, "").slice(0, 14);

  console.log(cyan("收货地址测试"));

  // ---------------------------------------------------------------- 准备数据
  const health = await api("GET", "/healthz");
  if (health.status !== 200) {
    console.log(red("服务不可用，请先启动服务"));
    process.exit(2);
  }

  const sellerToken = await registerAndLogin(seller, "ADDR-SELLER");
  grantAdmin(seller);
  const buyerToken = await registerAndLogin(buyer, "ADDR-BUYER");

  const category = await api("POST", "/api/v1/categories", {
    token: sellerToken,
    body: { name: `ADDR-CAT-${stamp}`, sort: 1 },
  });
  const categoryId = mustData(category, "创建分类").id;

  const product = await api("POST", "/api/v1/products", {
    token: sellerToken,
    body: {
      category_id: categoryId,
      name: `ADDR-PRODUCT-${stamp}`,
      description: "address test",
      price: "9.90",
      stock: 10,
    },
  });
  const productId = mustData(product, "创建商品").id;

  await api("PATCH", `/api/v1/products/${productId}/status`, {
    token: sellerToken,
    body: { status: 1 },
  });

  // ---------------------------------------------------------------- 1. 鉴权与参数
  const unauthorized = await api("GET", "/api/v1/addresses");
  checkCode(unauthorized, 401, 10003, "未登录访问地址列表被拒（401 / 10003）");

  const badPhone = await api("POST", "/api/v1/addresses", {
    token: buyerToken,
    body: {
      receiver_name: "张三",
      receiver_phone: "123",
      detail: "测试路 1 号",
    },
  });
  checkCode(badPhone, 400, 10001, "手机号格式错误被拒（400 / 10001）");

  const noDetail = await api("POST", "/api/v1/addresses", {
    token: buyerToken,
    body: {
      receiver_name: "张三",
      receiver_phone: "13800001111",
    },
  });
  checkCode(noDetail, 400, 10001, "缺少详细地址被拒（400 / 10001）");

  // ---------------------------------------------------------------- 2. 新增与默认
  const createA = await api("POST", "/api/v1/addresses", {
    token: buyerToken,
    body: {
      receiver_name: "张三",
      receiver_phone: "13800001111",
      province: "上海市",
      city: "上海市",
      district: "浦东新区",
      detail: "世纪大道 100 号",
    },
  });
  checkCode(createA, 200, 0, "创建第一条地址");
  const addressA = mustData(createA, "创建地址 A");
  check(addressA.is_default === true, "第一条地址自动成为默认");

  const createB = await api("POST", "/api/v1/addresses", {
    token: buyerToken,
    body: {
      receiver_name: "李四",
      receiver_phone: "13900002222",
      province: "浙江省",
      city: "杭州市",
      district: "西湖区",
      detail: "文三路 200 号",
      is_default: true,
    },
  });
  checkCode(createB, 200, 0, "创建第二条地址并指定默认");
  const addressB = mustData(createB, "创建地址 B");

  let list = await api("GET", "/api/v1/addresses", { token: buyerToken });
  let addresses = mustData(list, "查询地址列表");
  check(
    Array.isArray(addresses) &&
      addresses.length === 2 &&
      addresses[0].id === addressB.id &&
      addresses[0].is_default === true &&
      addresses[1].id === addressA.id &&
      addresses[1].is_default === false,
    "列表默认地址在前，旧默认被取消",
    JSON.stringify(addresses),
  );

  const setDefault = await api("PATCH", `/api/v1/addresses/${addressA.id}/default`, { token: buyerToken });
  checkCode(setDefault, 200, 0, "把地址 A 设为默认");

  list = await api("GET", "/api/v1/addresses", { token: buyerToken });
  addresses = mustData(list, "查询地址列表");
  check(
    addresses[0].id === addressA.id && addresses[0].is_default === true && addresses[1].is_default === false,
    "切换默认地址生效",
    JSON.stringify(addresses),
  );

  const updateA = await api("PUT", `/api/v1/addresses/${addressA.id}`, {
    token: buyerToken,
    body: {
      receiver_name: "张三",
      receiver_phone: "13800001111",
      province: "上海市",
      city: "上海市",
      district: "浦东新区",
      detail: "世纪大道 101 号",
      is_default: false,
    },
  });
  checkCode(updateA, 200, 0, "编辑当前默认地址（is_default=false）");

  list = await api("GET", "/api/v1/addresses", { token: buyerToken });
  addresses = mustData(list, "查询地址列表");
  check(
    addresses[0].id === addressA.id && addresses[0].is_default === true,
    "编辑默认地址不会丢失默认身份",
    JSON.stringify(addresses),
  );
  check(addresses[0].detail === "世纪大道 101 号", "编辑内容生效");

  // ---------------------------------------------------------------- 3. 地址上限
  let extrasOk = true;
  for (let i = 3; i <= 20; i += 1) {
    const created = await api("POST", "/api/v1/addresses", {
      token: buyerToken,
      body: {
        receiver_name: `批量${i}`,
        receiver_phone: `1380000${String(i).padStart(4, "0")}`,
        detail: `批量地址 ${i} 号`,
      },
    });
    if (created.status !== 200 || !dataOf(created)) {
      extrasOk = false;
    }
  }
  check(extrasOk, "批量创建地址补齐到 20 个");

  const overLimit = await api("POST", "/api/v1/addresses", {
    token: buyerToken,
    body: {
      receiver_name: "超限",
      receiver_phone: "13800009999",
      detail: "第 21 个地址",
    },
  });
  checkCode(overLimit, 400, 10001, "第 21 个地址被拒（400 / 10001）");

  // ---------------------------------------------------------------- 4. 越权
  const createSellerAddress = await api("POST", "/api/v1/addresses", {
    token: sellerToken,
    body: {
      receiver_name: "卖家",
      receiver_phone: "13700003333",
      detail: "卖家地址 1 号",
    },
  });
  const sellerAddress = mustData(createSellerAddress, "创建卖家地址");

  const crossUpdate = await api("PUT", `/api/v1/addresses/${sellerAddress.id}`, {
    token: buyerToken,
    body: {
      receiver_name: "越权",
      receiver_phone: "13800001111",
      detail: "越权地址",
    },
  });
  checkCode(crossUpdate, 404, 40009, "不能编辑别人的地址（404 / 40009）");

  const crossDefault = await api("PATCH", `/api/v1/addresses/${sellerAddress.id}/default`, { token: buyerToken });
  checkCode(crossDefault, 404, 40009, "不能把别人的地址设为默认（404 / 40009）");

  const crossDelete = await api("DELETE", `/api/v1/addresses/${sellerAddress.id}`, { token: buyerToken });
  checkCode(crossDelete, 404, 40009, "不能删除别人的地址（404 / 40009）");

  // ---------------------------------------------------------------- 5. 下单地址快照
  const cart = await api("POST", "/api/v1/cart/items", {
    token: buyerToken,
    body: { product_id: productId, quantity: 1 },
  });
  const cartItemId = mustData(cart, "加购").id;

  const noReceiver = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: { cart_item_ids: [cartItemId] },
  });
  checkCode(noReceiver, 400, 10001, "既没有地址也没有收货字段被拒（400 / 10001）");

  const foreignAddressOrder = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: { cart_item_ids: [cartItemId], address_id: sellerAddress.id },
  });
  checkCode(foreignAddressOrder, 404, 40009, "不能用别人的地址下单（404 / 40009）");

  // 故意传与地址 A 不同的 receiver_*，验证以地址快照为准
  const createOrder = await api("POST", "/api/v1/orders", {
    token: buyerToken,
    body: {
      cart_item_ids: [cartItemId],
      address_id: addressA.id,
      receiver_name: "应被忽略",
      receiver_phone: "13000000000",
      receiver_address: "应被忽略的地址",
    },
  });
  checkCode(createOrder, 200, 0, "使用地址簿下单");
  const order = mustData(createOrder, "用地址下单");

  const orderDetail = await api("GET", `/api/v1/orders/${order.id}`, { token: buyerToken });
  const orderData = mustData(orderDetail, "查询订单");
  const expectedAddress = fullAddress(addresses[0]);
  check(
    orderData.receiver_name === "张三" &&
      orderData.receiver_phone === "13800001111" &&
      orderData.receiver_address === expectedAddress,
    "下单收货信息来自地址快照（忽略请求里的 receiver_*）",
    `got name=${orderData.receiver_name}, phone=${orderData.receiver_phone}, address=${orderData.receiver_address}, want ${expectedAddress}`,
  );

  // ---------------------------------------------------------------- 6. 删除默认地址
  const deleteA = await api("DELETE", `/api/v1/addresses/${addressA.id}`, { token: buyerToken });
  checkCode(deleteA, 200, 0, "删除默认地址");

  list = await api("GET", "/api/v1/addresses", { token: buyerToken });
  addresses = mustData(list, "查询地址列表");
  check(
    addresses.every((item: any) => item.id !== addressA.id) &&
      addresses.length === 19 &&
      addresses.filter((item: any) => item.is_default === true).length === 1,
    "删除默认地址后自动提升另一条为默认",
    JSON.stringify(addresses),
  );

  const orderAfterDelete = await api("GET", `/api/v1/orders/${order.id}`, { token: buyerToken });
  const orderAfterDeleteData = mustData(orderAfterDelete, "查询订单");
  check(
    orderAfterDeleteData.receiver_name === "张三" &&
      orderAfterDeleteData.receiver_phone === "13800001111" &&
      orderAfterDeleteData.receiver_address === expectedAddress,
    "删除地址不影响历史订单快照",
  );

  // ---------------------------------------------------------------- 清理
  list = await api("GET", "/api/v1/addresses", { token: buyerToken });
  for (const item of mustData(list, "查询买家地址") as any[]) {
    await api("DELETE", `/api/v1/addresses/${item.id}`, { token: buyerToken });
  }
  list = await api("GET", "/api/v1/addresses", { token: sellerToken });
  for (const item of mustData(list, "查询卖家地址") as any[]) {
    await api("DELETE", `/api/v1/addresses/${item.id}`, { token: sellerToken });
  }
  await api("DELETE", `/api/v1/products/${productId}`, { token: sellerToken });
  await api("DELETE", `/api/v1/categories/${categoryId}`, { token: sellerToken });

  console.log(`\n${cyan("===")} 检查 ${checks} 项，失败 ${failures} 项`);
  if (failures > 0) {
    console.log(gray("提示：地址上限规则、错误码或快照字段变化时，请同步更新本脚本与文档"));
  }
  process.exit(failures === 0 ? 0 : 1);
}

main().catch((error) => {
  console.log(red(`收货地址测试异常: ${String(error)}`));
  process.exit(2);
});
